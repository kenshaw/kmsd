package crosstest

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kenshaw/kmsd"
	"github.com/kenshaw/kmsd/client"
	"github.com/kenshaw/kmsd/kmd"
	"github.com/kenshaw/kmsd/rpc"
	"github.com/kenshaw/kmsd/server"
	"github.com/kenshaw/kmsd/test/oracle"
)

// TestCClientAgainstCServer runs vlmcs against vlmcsd for each protocol
// version. It proves the oracle itself, which is step M1 of docs/PLAN.md.
func TestCClientAgainstCServer(t *testing.T) {
	t.Parallel()
	o := build(t)
	for _, version := range []string{"-4", "-5", "-6"} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			srv, err := o.StartServer(ctx, "127.0.0.1:0", oracle.ServerRand)
			if err != nil {
				t.Fatal(err)
			}
			defer srv.Stop()
			activate(t, o, srv.Addr, version)
		})
	}
}

// activate runs vlmcs against addr and fails the test unless the client
// accepts every response with no warning. vlmcs checks a response more
// strictly than Windows does, so a warning is a difference from vlmcsd.
func activate(t *testing.T, o *oracle.Oracle, addr string, args ...string) {
	t.Helper()
	activateAllowing(t, o, addr, nil, args...)
}

// ndr64WithoutBTFN is the warning of vlmcs for a server that accepts NDR64
// and not BTFN. vlmcsd with -N1 -B0 gets it too, because no Windows host
// answers that way.
const ndr64WithoutBTFN = "WARNING: Server's RPC protocol has NDR64 but no BTFN."

// activateAllowing is activate, with lines of the output that the test
// allows.
func activateAllowing(t *testing.T, o *oracle.Oracle, addr string, allow []string, args ...string) {
	t.Helper()
	out, err := o.RunClient(t.Context(), addr, oracle.ClientRand, append([]string{"-v"}, args...)...)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	text := string(out)
	for _, a := range allow {
		text = strings.ReplaceAll(text, a, "")
	}
	for _, bad := range []string{"Error", "Fatal", "Warning", "WARNING"} {
		if strings.Contains(text, bad) {
			t.Fatalf("vlmcs %v reported %q:\n%s", args, bad, text)
		}
	}
	if !strings.Contains(text, "Response from KMS server") {
		t.Fatalf("vlmcs %v printed no response:\n%s", args, text)
	}
}

// startGoServer starts the Go server on a free port of the loopback, with
// the embedded database and the real clock and randomness.
func startGoServer(t *testing.T, ndr64, btfn bool) string {
	t.Helper()
	p := kmsd.NewPolicy(kmd.Default())
	p.NDR64, p.NDR64Set = ndr64, true
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	srv := &server.Server{RPC: &rpc.Server{Handler: p, NDR64: p.NDR64, BTFN: btfn}}
	l, err := server.Listen(t.Context(), "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(l) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		<-done
	})
	return l.Addr().String()
}

// onOff names a setting in a subtest.
func onOff(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// TestCClientAgainstGoServer runs vlmcs against the Go server for each
// version, each transfer syntax and BTFN on and off, on both sides. This is
// step M7 of docs/PLAN.md. vlmcs fails on any difference from Microsoft RPC.
func TestCClientAgainstGoServer(t *testing.T) {
	t.Parallel()
	o := build(t)
	for _, srvNDR64 := range []bool{true, false} {
		for _, srvBTFN := range []bool{true, false} {
			addr := startGoServer(t, srvNDR64, srvBTFN)
			for _, version := range []string{"-4", "-5", "-6"} {
				for _, cliNDR64 := range []bool{true, false} {
					for _, cliBTFN := range []bool{true, false} {
						name := fmt.Sprintf("server-N%s-B%s/client%s-N%s-B%s", onOff(srvNDR64), onOff(srvBTFN), version, onOff(cliNDR64), onOff(cliBTFN))
						var allow []string
						if srvNDR64 && !srvBTFN {
							allow = []string{ndr64WithoutBTFN}
						}
						t.Run(name, func(t *testing.T) {
							t.Parallel()
							activateAllowing(t, o, addr, allow, version, "-n", "3", "-N"+onOff(cliNDR64), "-B"+onOff(cliBTFN))
						})
					}
				}
			}
		}
	}
}

// TestGoClientAgainstCServer runs the Go client against vlmcsd in the same
// matrix. This is step M8 of docs/PLAN.md.
func TestGoClientAgainstCServer(t *testing.T) {
	t.Parallel()
	o := build(t)
	db := kmd.Default()
	sku, err := client.FindSKU(db, "Windows 10 Enterprise")
	if err != nil {
		t.Fatal(err)
	}
	for _, srvNDR64 := range []bool{true, false} {
		for _, srvBTFN := range []bool{true, false} {
			srv, err := o.StartServer(t.Context(), "127.0.0.1:0", oracle.ServerRand, "-r0", "-N"+onOff(srvNDR64), "-B"+onOff(srvBTFN))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { srv.Stop() })
			for _, version := range []uint16{4, 5, 6} {
				for _, cliNDR64 := range []bool{true, false} {
					for _, cliBTFN := range []bool{true, false} {
						name := fmt.Sprintf("server-N%s-B%s/client-v%d-N%s-B%s", onOff(srvNDR64), onOff(srvBTFN), version, onOff(cliNDR64), onOff(cliBTFN))
						t.Run(name, func(t *testing.T) {
							t.Parallel()
							c := &client.Client{RPC: &rpc.Client{NDR64: cliNDR64, BTFN: cliBTFN, Multiplex: true}}
							conn, err := c.Dial(t.Context(), srv.Addr)
							if err != nil {
								t.Fatal(err)
							}
							defer conn.Close()
							for range 3 {
								base, err := c.NewRequest(db, sku)
								if err != nil {
									t.Fatal(err)
								}
								base.MajorVer = version
								reply, err := conn.Activate(base)
								if err != nil {
									t.Fatal(err)
								}
								if !reply.Result.OK() {
									t.Fatalf("the checks failed: %+v", reply.Result)
								}
								if reply.Response.Count != 50 {
									t.Errorf("the count is %d, and want 50", reply.Response.Count)
								}
							}
							if w := conn.Session().Warnings; len(w) != 0 {
								t.Errorf("the client warned: %q", w)
							}
						})
					}
				}
			}
		}
	}
}

// TestCClientAgainstAnImage runs vlmcs against a server that runs
// elsewhere, such as the image that CI builds (D12). KMSD_SERVER names its
// address. The test skips when it is not set.
func TestCClientAgainstAnImage(t *testing.T) {
	t.Parallel()
	addr := os.Getenv("KMSD_SERVER")
	if addr == "" {
		t.Skip("KMSD_SERVER is not set")
	}
	o := build(t)
	for _, version := range []string{"-4", "-5", "-6"} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			activate(t, o, addr, version, "-n", "3")
		})
	}
}
