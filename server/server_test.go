package server_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/kenshaw/kmsd"
	"github.com/kenshaw/kmsd/client"
	"github.com/kenshaw/kmsd/kmd"
	"github.com/kenshaw/kmsd/rpc"
	"github.com/kenshaw/kmsd/server"
)

func start(t *testing.T, set func(*server.Server)) (*server.Server, string) {
	t.Helper()
	p := kmsd.NewPolicy(kmd.Default())
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	srv := &server.Server{RPC: &rpc.Server{Handler: p, NDR64: p.NDR64, BTFN: true}, Metrics: &server.Metrics{}}
	if set != nil {
		set(srv)
	}
	l, err := server.Listen(t.Context(), "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(l) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		if err := <-done; !errors.Is(err, server.ErrShutdown) {
			t.Errorf("Serve returned %v, and want ErrShutdown", err)
		}
	})
	for !srv.Ready() {
		time.Sleep(time.Millisecond)
	}
	return srv, l.Addr().String()
}

func activate(t *testing.T, addr string, version uint16) error {
	t.Helper()
	db := kmd.Default()
	c := &client.Client{}
	conn, err := c.Dial(t.Context(), addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	base, err := c.NewRequest(db, 0)
	if err != nil {
		t.Fatal(err)
	}
	base.MajorVer = version
	reply, err := conn.Activate(base)
	if err != nil {
		return err
	}
	if !reply.Result.OK() {
		t.Errorf("the checks failed: %+v", reply.Result)
	}
	return nil
}

func TestTheGoClientActivatesAgainstTheGoServer(t *testing.T) {
	t.Parallel()
	srv, addr := start(t, nil)
	for _, v := range []uint16{4, 5, 6} {
		if err := activate(t, addr, v); err != nil {
			t.Fatalf("V%d: %v", v, err)
		}
	}
	if n := srv.Metrics.Accepted.Load(); n != 3 {
		t.Errorf("the server counted %d connections, and want 3", n)
	}
}

// TestTheLimitForOneAddress checks that a connection over MaxConnsPerIP is
// closed at once, and that the slot frees when a connection closes.
func TestTheLimitForOneAddress(t *testing.T) {
	t.Parallel()
	srv, addr := start(t, func(s *server.Server) { s.MaxConnsPerIP = 1 })
	var d net.Dialer
	hold, err := d.DialContext(t.Context(), "tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	for srv.Metrics.Open.Load() != 1 {
		time.Sleep(time.Millisecond)
	}
	if err := activate(t, addr, 6); err == nil {
		t.Fatal("a second connection from the same address was served")
	}
	if n := srv.Metrics.RefusedPerIP.Load(); n != 1 {
		t.Errorf("the server counted %d refusals, and want 1", n)
	}
	_ = hold.Close()
	for srv.Metrics.Open.Load() != 0 {
		time.Sleep(time.Millisecond)
	}
	if err := activate(t, addr, 6); err != nil {
		t.Fatalf("after the first connection closed: %v", err)
	}
}

// TestAnIdleConnectionTimesOut checks the deadline on each read.
func TestAnIdleConnectionTimesOut(t *testing.T) {
	t.Parallel()
	srv, addr := start(t, func(s *server.Server) { s.Timeout = 50 * time.Millisecond })
	var d net.Dialer
	c, err := d.DialContext(t.Context(), "tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatal("the server sent bytes to a client that sent none")
	}
	if n := srv.Metrics.TimedOut.Load(); n != 1 {
		t.Errorf("the server counted %d time outs, and want 1", n)
	}
}

// TestShutdownClosesOpenConnections checks that Shutdown fails readiness at
// once, and closes a connection that is still open at its deadline.
func TestShutdownClosesOpenConnections(t *testing.T) {
	t.Parallel()
	p := kmsd.NewPolicy(kmd.Default())
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	srv := &server.Server{RPC: &rpc.Server{Handler: p}, Metrics: &server.Metrics{}}
	l, err := server.Listen(t.Context(), "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(l) }()
	for !srv.Ready() {
		time.Sleep(time.Millisecond)
	}
	var d net.Dialer
	c, err := d.DialContext(t.Context(), "tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for srv.Metrics.Open.Load() != 1 {
		time.Sleep(time.Millisecond)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if err := srv.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Shutdown returned %v, and want the deadline", err)
	}
	if srv.Ready() {
		t.Error("the server is ready after Shutdown")
	}
	if n := srv.Metrics.Open.Load(); n != 0 {
		t.Errorf("%d connections are open after Shutdown", n)
	}
}

func TestIsPrivate(t *testing.T) {
	t.Parallel()
	for ip, want := range map[string]bool{
		"127.0.0.1":       true,
		"10.1.2.3":        true,
		"172.16.0.1":      true,
		"172.31.255.255":  true,
		"172.32.0.1":      false,
		"192.168.1.1":     true,
		"169.254.1.1":     true,
		"8.8.8.8":         false,
		"::1":             true,
		"fe80::1":         true,
		"fd00::1":         true,
		"2001:db8::1":     false,
		"::ffff:10.0.0.1": true,
		"::ffff:8.8.8.8":  false,
		"not an address":  false,
	} {
		if got := server.IsPrivate(ip); got != want {
			t.Errorf("IsPrivate(%q) = %v, and want %v", ip, got, want)
		}
	}
}
