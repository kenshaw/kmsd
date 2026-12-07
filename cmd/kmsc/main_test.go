package main

import (
	"bytes"
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/kenshaw/kmsd"
	"github.com/kenshaw/kmsd/kmd"
	"github.com/kenshaw/kmsd/rpc"
	"github.com/kenshaw/kmsd/server"
)

func startServer(t *testing.T) string {
	t.Helper()
	p := kmsd.NewPolicy(kmd.Default())
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	srv := &server.Server{RPC: &rpc.Server{Handler: p, NDR64: p.NDR64, BTFN: true}}
	l, err := server.Listen(t.Context(), "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})
	return l.Addr().String()
}

func TestKmscActivates(t *testing.T) {
	t.Parallel()
	addr := startServer(t)
	for _, args := range [][]string{
		{"-4", "-n", "2"},
		{"-5", "-n", "1", "-w", "kmsd.test", "-c", "11111111-2222-4333-8444-555555555555"},
		{"-6", "-T", "-n", "2", "--verbose"},
		{"-6", "-N=false", "-B=false", "-p", "-n", "1"},
	} {
		var out bytes.Buffer
		if err := runMain(t.Context(), append(args, addr), &out); err != nil {
			t.Fatalf("kmsc %v: %v\n%s", args, err, out.String())
		}
		if strings.Contains(out.String(), "WARNING") || !strings.Contains(out.String(), " -> ") {
			t.Errorf("kmsc %v printed:\n%s", args, out.String())
		}
	}
}

func TestKmscReportsARefusal(t *testing.T) {
	t.Parallel()
	addr := startServer(t)
	var out bytes.Buffer
	err := runMain(t.Context(), []string{"-6", "-n", "1", "-r", "1001", addr}, &out)
	if err == nil || !strings.Contains(out.String(), "Error 0x8007000D") {
		t.Fatalf("got %v and\n%s", err, out.String())
	}
}

func TestKmscListsProducts(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	if err := runMain(t.Context(), []string{"-x"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Windows 10 Enterprise") {
		t.Errorf("the list is\n%s", out.String())
	}
}

func TestKmscFailsWithNoServer(t *testing.T) {
	t.Parallel()
	var lc net.ListenConfig
	l, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	var out bytes.Buffer
	if err := runMain(t.Context(), []string{addr}, &out); err == nil {
		t.Fatal("kmsc succeeded with no server")
	}
}
