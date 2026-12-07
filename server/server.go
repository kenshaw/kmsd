// Package server joins the RPC layer to TCP listeners. It holds the limits
// of D15, the deadlines, the protection against clients with public
// addresses, and the graceful shutdown of D11. It ports the server half of
// network.c of vlmcsd at the reference commit (D1).
package server

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kenshaw/kmsd/rpc"
)

// DefaultTimeout is the time that a connection can be idle, ServerTimeout
// in shared_globals.c.
const DefaultTimeout = 30 * time.Second

// Server serves KMS on TCP. Set its fields, then call Serve for each
// listener. Its fields do not change after the first call of Serve.
type Server struct {
	// RPC answers the PDUs of each connection.
	RPC *rpc.Server
	// Timeout is the time that a read or a write can wait, the -t of
	// vlmcsd. 0 means DefaultTimeout.
	Timeout time.Duration
	// MaxConns is the count of connections that the server serves at the
	// same time, the -m of vlmcsd. The listener waits while the count is
	// reached, as vlmcsd does. 0 means no limit.
	MaxConns int
	// MaxConnsPerIP is the count of connections from one address that the
	// server serves at the same time. A connection over it is closed at once
	// (D15). 0 means no limit.
	MaxConnsPerIP int
	// RejectPublic closes a connection from a public address, bit 2 of the
	// PublicIPProtectionLevel of vlmcsd.
	RejectPublic bool
	// Logger logs the connections. nil logs nothing.
	Logger *slog.Logger
	// Metrics counts the connections. nil counts nothing.
	Metrics *Metrics
	// Rand is the source of the first association group. nil means
	// crypto/rand (D14).
	Rand io.Reader

	once       sync.Once
	sem        chan struct{}
	group      atomic.Uint32
	mu         sync.Mutex
	listeners  map[net.Listener]struct{}
	conns      map[net.Conn]struct{}
	perIP      map[string]int
	shutdown   atomic.Bool
	wg         sync.WaitGroup
	initErr    error
	listening  atomic.Int32
	shutdownCh chan struct{}
}

// Metrics counts what the server does. Every field is safe to read while the
// server runs.
type Metrics struct {
	// Open is the count of open connections.
	Open atomic.Int64
	// Accepted is the count of connections accepted.
	Accepted atomic.Uint64
	// RefusedPerIP is the count of connections closed by MaxConnsPerIP.
	RefusedPerIP atomic.Uint64
	// RefusedPublic is the count of connections closed by RejectPublic.
	RefusedPublic atomic.Uint64
	// ClosedByLimit is the count of connections that the server closed
	// because of what the client sent (rpc.ErrClosed).
	ClosedByLimit atomic.Uint64
	// TimedOut is the count of connections that a deadline closed.
	TimedOut atomic.Uint64
}

// Errors.
const (
	// ErrShutdown is returned by Serve after Shutdown.
	ErrShutdown Error = "the server is shut down"
	// ErrNoRPC is the error for a Server with no RPC server.
	ErrNoRPC Error = "the server has no RPC server"
)

// Error is an error of this package.
type Error string

// Error satisfies the error interface.
func (err Error) Error() string { return string(err) }

// Ready reports whether the server listens and is not shutting down. The
// operations port answers /readyz with it (D11).
func (s *Server) Ready() bool {
	return !s.shutdown.Load() && s.listening.Load() > 0
}

// Serve accepts connections on l until Shutdown or until the listener
// fails. It closes l when it returns.
func (s *Server) Serve(l net.Listener) error {
	if err := s.init(); err != nil {
		return err
	}
	s.mu.Lock()
	if s.shutdown.Load() {
		s.mu.Unlock()
		_ = l.Close()
		return ErrShutdown
	}
	s.listeners[l] = struct{}{}
	s.mu.Unlock()
	s.listening.Add(1)
	defer func() {
		s.listening.Add(-1)
		s.mu.Lock()
		delete(s.listeners, l)
		s.mu.Unlock()
		_ = l.Close()
	}()
	for {
		if s.sem != nil {
			select {
			case s.sem <- struct{}{}:
			case <-s.shutdownCh:
				return ErrShutdown
			}
		}
		c, err := l.Accept()
		if err != nil {
			if s.sem != nil {
				<-s.sem
			}
			if s.shutdown.Load() {
				return ErrShutdown
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			return fmt.Errorf("accepting a connection: %w", err)
		}
		group := s.group.Add(1)
		if !s.track(c) {
			if s.sem != nil {
				<-s.sem
			}
			continue
		}
		s.wg.Go(func() {
			defer func() {
				if s.sem != nil {
					<-s.sem
				}
			}()
			s.serve(c, group)
		})
	}
}

// Shutdown stops the listeners, then waits for the open connections until
// ctx ends, and then closes them. It fails readiness at once.
func (s *Server) Shutdown(ctx context.Context) error {
	if err := s.init(); err != nil {
		return err
	}
	s.mu.Lock()
	if !s.shutdown.Swap(true) {
		close(s.shutdownCh)
	}
	for l := range s.listeners {
		_ = l.Close()
	}
	s.mu.Unlock()
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
	}
	s.mu.Lock()
	for c := range s.conns {
		_ = c.Close()
	}
	s.mu.Unlock()
	<-done
	return ctx.Err()
}

// deadlineConn sets the deadline before each read and each write, which is
// what SO_RCVTIMEO and SO_SNDTIMEO do for vlmcsd.
type deadlineConn struct {
	net.Conn

	timeout time.Duration
}

func (c *deadlineConn) Read(p []byte) (int, error) {
	if err := c.SetReadDeadline(deadline(c.timeout)); err != nil {
		return 0, err
	}
	return c.Conn.Read(p)
}

func (c *deadlineConn) Write(p []byte) (int, error) {
	if err := c.SetWriteDeadline(deadline(c.timeout)); err != nil {
		return 0, err
	}
	return c.Conn.Write(p)
}

func hostOf(a net.Addr) string {
	if ta, ok := a.(*net.TCPAddr); ok {
		return ta.IP.String()
	}
	host, _, err := net.SplitHostPort(a.String())
	if err != nil {
		return a.String()
	}
	return host
}

// IsPrivate reports whether ip is an address that isPrivateIPAddress in
// network.c counts as private: the IPv4 loopback, private and link local
// ranges, the IPv6 loopback, and every IPv6 address outside 2000::/3. An
// IPv4 address in IPv6 form counts as IPv4, as it does on the IPv4 socket
// of vlmcsd.
func IsPrivate(ip string) bool {
	a := net.ParseIP(ip)
	if a == nil {
		return false
	}
	if v4 := a.To4(); v4 != nil {
		switch {
		case v4[0] == 127, v4[0] == 10,
			v4[0] == 192 && v4[1] == 168,
			v4[0] == 169 && v4[1] == 254,
			v4[0] == 172 && v4[1]&0xf0 == 16:
			return true
		}
		return false
	}
	if a.Equal(net.IPv6loopback) {
		return true
	}
	return a[0]&0xe0 != 0x20
}

// Listen listens on addr, which is a host and an optional port, as the -L
// of vlmcsd takes it. The default port is 1688.
func Listen(ctx context.Context, addr string) (net.Listener, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		host, port = strings.TrimSuffix(strings.TrimPrefix(addr, "["), "]"), strconv.Itoa(DefaultPort)
	}
	var lc net.ListenConfig
	l, err := lc.Listen(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return nil, fmt.Errorf("listening on %s: %w", addr, err)
	}
	return l, nil
}

// DefaultPort is the TCP port of KMS.
const DefaultPort = 1688

func (s *Server) init() error {
	s.once.Do(func() {
		if s.RPC == nil {
			s.initErr = ErrNoRPC
			return
		}
		if s.MaxConns > 0 {
			s.sem = make(chan struct{}, s.MaxConns)
		}
		s.listeners = make(map[net.Listener]struct{})
		s.conns = make(map[net.Conn]struct{})
		s.perIP = make(map[string]int)
		s.shutdownCh = make(chan struct{})
		// runServer in network.c starts the association group at a random
		// number and adds 1 for each connection.
		var b [4]byte
		r := s.Rand
		if r == nil {
			r = defaultRand
		}
		if _, err := io.ReadFull(r, b[:]); err != nil {
			s.initErr = fmt.Errorf("reading the first association group: %w", err)
			return
		}
		s.group.Store(binary.LittleEndian.Uint32(b[:]))
	})
	return s.initErr
}

// track adds the connection to the open ones, or closes it at once when a
// limit refuses it.
func (s *Server) track(c net.Conn) bool {
	ip := hostOf(c.RemoteAddr())
	if s.Metrics != nil {
		s.Metrics.Accepted.Add(1)
	}
	if s.RejectPublic && !IsPrivate(ip) {
		s.debug("closing a connection from a public address", "ip", ip)
		if s.Metrics != nil {
			s.Metrics.RefusedPublic.Add(1)
		}
		_ = c.Close()
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shutdown.Load() {
		_ = c.Close()
		return false
	}
	if s.MaxConnsPerIP > 0 && s.perIP[ip] >= s.MaxConnsPerIP {
		s.debug("closing a connection over the limit for one address", "ip", ip)
		if s.Metrics != nil {
			s.Metrics.RefusedPerIP.Add(1)
		}
		_ = c.Close()
		return false
	}
	s.perIP[ip]++
	s.conns[c] = struct{}{}
	if s.Metrics != nil {
		s.Metrics.Open.Add(1)
	}
	return true
}

func (s *Server) untrack(c net.Conn) {
	ip := hostOf(c.RemoteAddr())
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.conns[c]; !ok {
		return
	}
	delete(s.conns, c)
	if s.perIP[ip]--; s.perIP[ip] <= 0 {
		delete(s.perIP, ip)
	}
	if s.Metrics != nil {
		s.Metrics.Open.Add(-1)
	}
}

// serve is serveClient: it serves one connection and closes it.
func (s *Server) serve(c net.Conn, group uint32) {
	defer s.untrack(c)
	defer c.Close()
	ip := hostOf(c.RemoteAddr())
	s.debug("connection accepted", "ip", ip)
	_, port, _ := net.SplitHostPort(c.LocalAddr().String())
	err := s.RPC.Serve(&deadlineConn{Conn: c, timeout: s.timeout()}, rpc.Conn{
		AssocGroup: group,
		Port:       port,
		IP:         ip,
	})
	var ne net.Error
	switch {
	case err == nil:
	case errors.Is(err, rpc.ErrClosed):
		if s.Metrics != nil {
			s.Metrics.ClosedByLimit.Add(1)
		}
	case errors.As(err, &ne) && ne.Timeout():
		if s.Metrics != nil {
			s.Metrics.TimedOut.Add(1)
		}
	}
	s.debug("connection closed", "ip", ip, "error", err)
}

func (s *Server) timeout() time.Duration {
	if s.Timeout > 0 {
		return s.Timeout
	}
	return DefaultTimeout
}

// debug logs at the debug level, which is the only level where a log line
// holds the address of a client (D11).
func (s *Server) debug(msg string, args ...any) {
	if s.Logger != nil {
		s.Logger.Debug(msg, args...)
	}
}
