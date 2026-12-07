// Package oracle reads the golden files that the C oracle wrote into
// testdata/oracle (D13, D21). Only tests use it.
package oracle

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Error is an error of this package.
type Error string

// Error satisfies the error interface.
func (err Error) Error() string { return string(err) }

// ErrFormat is the error for a golden file that this package cannot read.
const ErrFormat Error = "the golden file is not in the format of the oracle"

// Recording is one conversation between vlmcs and vlmcsd.
type Recording struct {
	// Name is the name of the scenario.
	Name string
	// Server and Client are the command lines.
	Server, Client string
	// Time is the fixed time of both programs, in seconds since 1970.
	Time int64
	// ServerRand and ClientRand are the values that rand returned.
	ServerRand, ClientRand uint32
	// Port is the port that the server listened on.
	Port string
	// PDUs are the PDUs in the order that they crossed.
	PDUs []PDU
}

// PDU is one protocol data unit.
type PDU struct {
	// FromClient is true for a PDU from the client.
	FromClient bool
	Bytes      []byte
}

// Dir returns the directory of the golden files, found from the working
// directory of a test in any package of the root module.
func Dir() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for d := wd; ; d = filepath.Dir(d) {
		p := filepath.Join(d, "testdata", "oracle")
		if _, err := os.Stat(filepath.Join(p, "known-answers.txt")); err == nil {
			return p, nil
		}
		if filepath.Dir(d) == d {
			return "", fmt.Errorf("finding testdata/oracle from %s: %w", wd, os.ErrNotExist)
		}
	}
}

// Read reads the recording of the scenario name.
func Read(name string) (*Recording, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Join(dir, name+".txt"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := &Recording{Name: name}
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 64*1024), 1024*1024)
	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, _ := strings.Cut(line, " ")
		switch key {
		case "server":
			r.Server = value
		case "client":
			r.Client = value
		case "port":
			r.Port = value
		case "time", "serverrand", "clientrand":
			n, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("reading %s of %s: %w", key, name, ErrFormat)
			}
			switch key {
			case "time":
				r.Time = n
			case "serverrand":
				r.ServerRand = uint32(n)
			default:
				r.ClientRand = uint32(n)
			}
		case "C", "S":
			b, err := hex.DecodeString(value)
			if err != nil {
				return nil, fmt.Errorf("reading a PDU of %s: %w", name, ErrFormat)
			}
			r.PDUs = append(r.PDUs, PDU{FromClient: key == "C", Bytes: b})
		default:
			return nil, fmt.Errorf("reading the key %q of %s: %w", key, name, ErrFormat)
		}
	}
	return r, s.Err()
}

// Names returns the names of every recorded scenario.
func Names() ([]string, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	matches, err := filepath.Glob(filepath.Join(dir, "*.txt"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, m := range matches {
		name := strings.TrimSuffix(filepath.Base(m), ".txt")
		if name != "known-answers" {
			out = append(out, name)
		}
	}
	return out, nil
}

// Clock returns the fixed clock of the recording.
func (r *Recording) Clock() func() time.Time {
	return func() time.Time { return time.Unix(r.Time, 0) }
}

// Rand32 is the rand32 macro of types.h when every call of rand returns k.
// glibc has a RAND_MAX of 0x7fffffff, so the macro is the second form, two
// calls of rand.
func Rand32(k uint32) uint32 { return k<<1 | k&1 }

// Rand returns a reader whose every 4 bytes are Rand32(k), little endian,
// which is what get16RandomBytes writes when every call of rand returns k.
func Rand(k uint32) io.Reader { return &repeat{v: Rand32(k)} }

type repeat struct {
	v   uint32
	off int
}

func (r *repeat) Read(p []byte) (int, error) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], r.v)
	for i := range p {
		p[i] = b[r.off%4]
		r.off++
	}
	return len(p), nil
}

// Exchange is one KMS request and what the server sent back.
type Exchange struct {
	// Request is the KMS request, from the version on.
	Request []byte
	// Response is the KMS response, or nil when the server sent a status.
	Response []byte
	// Status is the status that ends the RPC response, or the code of a
	// fault.
	Status uint32
	// NDR64 is true when the request used the NDR64 transfer syntax.
	NDR64 bool
	// Fault is true when the server answered with a fault PDU.
	Fault bool
}

// The packet types of rpc.h.
const (
	ptRequest  = 0
	ptResponse = 2
	ptFault    = 3
)

// Exchanges returns the KMS requests in the recording and the answers to
// them. It reads the stub data of a request PDU and of a response PDU with
// the layouts RPC_REQUEST64 and RPC_RESPONSE64 of rpc.h. The return code
// follows the data, as rpcRequest writes it.
func (r *Recording) Exchanges() ([]Exchange, error) {
	le := binary.LittleEndian
	var out []Exchange
	for i, p := range r.PDUs {
		if !p.FromClient || p.Bytes[2] != ptRequest {
			continue
		}
		if i+1 >= len(r.PDUs) {
			return nil, fmt.Errorf("finding the answer to request %d of %s: %w", i, r.Name, ErrFormat)
		}
		b := p.Bytes
		var e Exchange
		// The NDR32 layout has the 32 bit data length at offset 24, and it
		// equals the bytes that follow the 32 bytes of headers.
		if len(b) >= 32 && int(le.Uint32(b[24:])) == len(b)-32 {
			e.Request = b[32:]
		} else {
			e.NDR64 = true
			e.Request = b[40:]
		}
		a := r.PDUs[i+1].Bytes
		switch a[2] {
		case ptFault:
			e.Fault = true
			e.Status = le.Uint32(a[24:])
		case ptResponse:
			if e.NDR64 {
				n := le.Uint64(a[24:])
				if le.Uint64(a[32:]) != 0 {
					e.Response = a[48 : 48+n]
					e.Status = le.Uint32(a[48+n:])
				} else {
					e.Status = le.Uint32(a[40:])
				}
			} else {
				n := le.Uint32(a[24:])
				if le.Uint32(a[28:]) != 0 {
					e.Response = a[36 : 36+n]
					e.Status = le.Uint32(a[36+n:])
				} else {
					e.Status = le.Uint32(a[32:])
				}
			}
		default:
			return nil, fmt.Errorf("reading the answer to request %d of %s: %w", i, r.Name, ErrFormat)
		}
		out = append(out, e)
	}
	return out, nil
}

// KnownAnswers returns the lines of one kind from the known answer vectors.
// Each line is its fields after the kind.
func KnownAnswers(kind string) ([][]string, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Join(dir, "known-answers.txt"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out [][]string
	s := bufio.NewScanner(f)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) > 0 && fields[0] == kind {
			out = append(out, fields[1:])
		}
	}
	return out, s.Err()
}

// Settings are the flags of vlmcsd in a recording that change an answer.
type Settings struct {
	// Randomization is -r.
	Randomization int
	// HostBuild is -H, and LCID is -C.
	HostBuild, LCID int
	// Whitelisting is -K.
	Whitelisting int
	// NDR64 and BTFN are -N and -B. NDR64Set is true when -N is there.
	NDR64, BTFN, NDR64Set bool
}

// Settings reads the flags of the server command line.
func (r *Recording) Settings() (Settings, error) {
	s := Settings{NDR64: true, BTFN: true}
	args := strings.Fields(r.Server)
	num := func(i int) (int, error) {
		if i >= len(args) {
			return 0, fmt.Errorf("reading the flags %q: %w", r.Server, ErrFormat)
		}
		return strconv.Atoi(args[i])
	}
	var err error
	for i := 0; i < len(args) && err == nil; i++ {
		switch a := args[i]; {
		case a == "-r":
			i++
			s.Randomization, err = num(i)
		case strings.HasPrefix(a, "-r") && len(a) == 3:
			s.Randomization = int(a[2] - '0')
		case a == "-H":
			i++
			s.HostBuild, err = num(i)
		case a == "-C":
			i++
			s.LCID, err = num(i)
		case strings.HasPrefix(a, "-K") && len(a) == 3:
			s.Whitelisting = int(a[2] - '0')
		case a == "-N0", a == "-N1":
			s.NDR64, s.NDR64Set = a == "-N1", true
		case a == "-B0", a == "-B1":
			s.BTFN = a == "-B1"
		}
	}
	return s, err
}
