// Package oracle builds vlmcsd and vlmcs, the C programs that kmsd ports, and
// runs them with a fixed clock and fixed random numbers. Their answers count
// as right (D13). D21 says how the oracle is built.
package oracle

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// Time is the fixed time of the oracle, 2026-01-01 00:00:00 UTC, in seconds
// since 1970.
const Time = 1767225600

// The values that rand returns in the C server and in the C client. They
// differ, so that the IV of a request and the IV of a response differ, which
// vlmcs checks.
const (
	ServerRand = 0x11
	ClientRand = 0x22
)

//go:embed csrc/fixed.c
var fixedSource []byte

//go:embed csrc/kat.c
var katSource []byte

// Oracle holds the paths of the built C programs.
type Oracle struct {
	// Server is vlmcsd.
	Server string
	// Client is vlmcs.
	Client string
	// Fixed is the library that fixes the clock and the random numbers.
	Fixed string
	// KAT prints the known answer vectors of the ciphers.
	KAT string
}

// Upstream returns the directory that holds the C source at the reference
// commit. KMSD_UPSTREAM names it, and the default is the directory upstream
// in the root of the repository. docs/UPSTREAM.md says how to fetch it.
func Upstream() (string, error) {
	dir := os.Getenv("KMSD_UPSTREAM")
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("reading the working directory: %w", err)
		}
		for d := wd; ; d = filepath.Dir(d) {
			if _, err := os.Stat(filepath.Join(d, "upstream", "src", "kms.c")); err == nil {
				dir = filepath.Join(d, "upstream")
				break
			}
			if filepath.Dir(d) == d {
				return "", ErrNoUpstream
			}
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "src", "kms.c")); err != nil {
		return "", fmt.Errorf("reading %s: %w", dir, ErrNoUpstream)
	}
	return dir, nil
}

// Error is an error of the oracle.
type Error string

// Error satisfies the error interface.
func (err Error) Error() string { return string(err) }

// Errors.
const (
	// ErrNoUpstream is the error when the C source is not there.
	ErrNoUpstream Error = "finding the C source of vlmcsd: clone it into upstream as docs/UPSTREAM.md says, or set KMSD_UPSTREAM"
	// ErrNotListening is the error when vlmcsd does not listen in time.
	ErrNotListening Error = "the server does not listen"
)

// Build builds the oracle from the C source in upstream into dir.
func Build(ctx context.Context, upstream, dir string) (*Oracle, error) {
	src := filepath.Join(dir, "vlmcsd")
	if err := os.CopyFS(src, os.DirFS(upstream)); err != nil {
		return nil, fmt.Errorf("copying the C source: %w", err)
	}
	// -fcommon, because the code of 2023 defines a global in more than one
	// file, which a compiler newer than GCC 10 refuses by default.
	// -ftrivial-auto-var-init=zero, because vlmcs sends the bytes after the
	// workstation name from a buffer that it never clears, and vlmcsd sends a
	// pad byte of the bind ack the same way. Zero makes the bytes the same on
	// every run, and kmsd writes zero there too (D21).
	if err := run(ctx, src, "make", "vlmcsd", "vlmcs", "CFLAGS=-O1 -w -fcommon -ftrivial-auto-var-init=zero"); err != nil {
		return nil, err
	}
	o := &Oracle{
		Server: filepath.Join(src, "bin", "vlmcsd"),
		Client: filepath.Join(src, "bin", "vlmcs"),
		Fixed:  filepath.Join(dir, "fixed.so"),
		KAT:    filepath.Join(dir, "kat"),
	}
	for name, b := range map[string][]byte{"fixed.c": fixedSource, "kat.c": katSource} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			return nil, fmt.Errorf("writing %s: %w", name, err)
		}
	}
	if err := run(ctx, dir, "cc", "-shared", "-fPIC", "-O1", "-o", o.Fixed, "fixed.c"); err != nil {
		return nil, err
	}
	csrc := filepath.Join(src, "src")
	if err := run(ctx, dir, "cc", "-w", "-O1", "-I"+csrc, "-o", o.KAT, "kat.c",
		filepath.Join(csrc, "crypto.c"), filepath.Join(csrc, "crypto_internal.c")); err != nil {
		return nil, err
	}
	return o, nil
}

func run(ctx context.Context, dir, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("running %s in %s: %w\n%s", name, dir, err, out)
	}
	return nil
}

var shared struct {
	once sync.Once
	o    *Oracle
	err  error
}

// Shared builds the oracle once for the process, in a directory that lives
// as long as the process. A test calls it, and a test that has no C source
// skips.
func Shared(ctx context.Context) (*Oracle, error) {
	shared.once.Do(func() {
		var upstream, dir string
		if upstream, shared.err = Upstream(); shared.err != nil {
			return
		}
		if dir, shared.err = os.MkdirTemp("", "kmsd-oracle-"); shared.err != nil {
			return
		}
		shared.o, shared.err = Build(ctx, upstream, dir)
	})
	return shared.o, shared.err
}

// Env returns the environment that fixes the clock and the random numbers
// of a C program.
func (o *Oracle) Env(seconds int64, rnd int) []string {
	return append(os.Environ(),
		"LD_PRELOAD="+o.Fixed,
		"KMSD_ORACLE_TIME="+strconv.FormatInt(seconds, 10),
		"KMSD_ORACLE_RAND="+strconv.Itoa(rnd),
	)
}

// KnownAnswers returns the output of the known answer program.
func (o *Oracle) KnownAnswers(ctx context.Context) ([]byte, error) {
	out, err := exec.CommandContext(ctx, o.KAT).Output()
	if err != nil {
		return nil, fmt.Errorf("running the known answer program: %w", err)
	}
	return out, nil
}

// Server is a running vlmcsd.
type Server struct {
	// Addr is the address that it listens on.
	Addr string
	cmd  *exec.Cmd
	out  bytes.Buffer
}

// StartServer starts vlmcsd in the foreground, listening on addr, with the
// fixed clock and the random value rnd. An addr with port 0 takes a free
// port. args are more flags of vlmcsd.
func (o *Oracle) StartServer(ctx context.Context, addr string, rnd int, args ...string) (*Server, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("reading the address %s: %w", addr, err)
	}
	if port == "0" {
		if port, err = freePort(ctx, host); err != nil {
			return nil, err
		}
	}
	s := &Server{Addr: net.JoinHostPort(host, port)}
	s.cmd = exec.CommandContext(ctx, o.Server, append([]string{"-D", "-e", "-L", s.Addr}, args...)...)
	s.cmd.Env = o.Env(Time, rnd)
	s.cmd.Stdout = &s.out
	s.cmd.Stderr = &s.out
	if err := s.cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting vlmcsd: %w", err)
	}
	var d net.Dialer
	for range 100 {
		c, err := d.DialContext(ctx, "tcp", s.Addr)
		if err == nil {
			_ = c.Close()
			return s, nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.Stop()
	return nil, fmt.Errorf("waiting for vlmcsd on %s: %w\n%s", s.Addr, ErrNotListening, s.out.String())
}

// Stop stops the server and returns what it logged.
func (s *Server) Stop() string {
	_ = s.cmd.Process.Kill()
	_ = s.cmd.Wait()
	return s.out.String()
}

func freePort(ctx context.Context, host string) (string, error) {
	var lc net.ListenConfig
	l, err := lc.Listen(ctx, "tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		return "", fmt.Errorf("finding a free port: %w", err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return port, nil
}

// RunClient runs vlmcs against addr with the fixed clock and the random
// value rnd, and returns what it printed. args are more flags of vlmcs.
func (o *Oracle) RunClient(ctx context.Context, addr string, rnd int, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, o.Client, append(args, addr)...)
	cmd.Env = o.Env(Time, rnd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("running vlmcs %v: %w", args, err)
	}
	return out, nil
}

// PDU is one protocol data unit that the recorder saw.
type PDU struct {
	// FromClient is true for a PDU from the client to the server.
	FromClient bool
	// Bytes is the PDU, header included.
	Bytes []byte
}

// Recorder is a TCP proxy that records every PDU between a client and a
// server, in the order that it forwards them.
type Recorder struct {
	// Addr is the address that the client dials.
	Addr string
	l    net.Listener
	mu   sync.Mutex
	pdus []PDU
	wg   sync.WaitGroup
}

// Record starts a recorder in front of the server at target.
func Record(ctx context.Context, target string) (*Recorder, error) {
	var lc net.ListenConfig
	l, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listening for the recorder: %w", err)
	}
	r := &Recorder{Addr: l.Addr().String(), l: l}
	r.wg.Go(func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			var d net.Dialer
			s, err := d.DialContext(ctx, "tcp", target)
			if err != nil {
				_ = c.Close()
				continue
			}
			r.serve(c, s)
		}
	})
	return r, nil
}

// readPDU reads one PDU. The length is at offset 8 of the header, as in
// RPC_HEADER of rpc.h.
func readPDU(r io.Reader) ([]byte, error) {
	head := make([]byte, 16)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, err
	}
	n := int(binary.LittleEndian.Uint16(head[8:]))
	if n < 16 {
		return nil, fmt.Errorf("reading a PDU of %d bytes: %w", n, io.ErrUnexpectedEOF)
	}
	pdu := make([]byte, n)
	copy(pdu, head)
	if _, err := io.ReadFull(r, pdu[16:]); err != nil {
		return nil, err
	}
	return pdu, nil
}

// Close stops the recorder and returns the PDUs that it saw.
func (r *Recorder) Close() []PDU {
	_ = r.l.Close()
	r.wg.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pdus
}

// serve forwards one connection, one PDU at a time, until either side
// closes. Each side of KMS waits for the answer before it sends again, so a
// PDU at a time keeps the order.
func (r *Recorder) serve(c, s net.Conn) {
	defer c.Close()
	defer s.Close()
	var wg sync.WaitGroup
	copyPDUs := func(dst, src net.Conn, fromClient bool) {
		defer wg.Done()
		for {
			pdu, err := readPDU(src)
			if err != nil {
				_ = dst.Close()
				return
			}
			r.mu.Lock()
			r.pdus = append(r.pdus, PDU{FromClient: fromClient, Bytes: pdu})
			r.mu.Unlock()
			if _, err := dst.Write(pdu); err != nil {
				return
			}
		}
	}
	wg.Add(2)
	go copyPDUs(s, c, true)
	go copyPDUs(c, s, false)
	wg.Wait()
}
