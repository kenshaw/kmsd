package rpc_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/kenshaw/kmsd"
	"github.com/kenshaw/kmsd/internal/oracle"
	"github.com/kenshaw/kmsd/kmd"
	"github.com/kenshaw/kmsd/rpc"
)

// replay is a connection that reads what the other side sent in a recording
// and keeps what this side writes.
type replay struct {
	in  *bytes.Reader
	out bytes.Buffer
}

func (r *replay) Read(p []byte) (int, error)  { return r.in.Read(p) }
func (r *replay) Write(p []byte) (int, error) { return r.out.Write(p) }

func side(rec *oracle.Recording, fromClient bool) []byte {
	var b []byte
	for _, p := range rec.PDUs {
		if p.FromClient == fromClient {
			b = append(b, p.Bytes...)
		}
	}
	return b
}

func serverFor(tb testing.TB, rec *oracle.Recording) *rpc.Server {
	tb.Helper()
	set, err := rec.Settings()
	if err != nil {
		tb.Fatal(err)
	}
	p := kmsd.NewPolicy(kmd.Default())
	p.Now = rec.Clock()
	p.Rand = oracle.Rand(rec.ServerRand)
	p.RandomizationLevel = set.Randomization
	p.HostBuild = uint16(set.HostBuild)
	p.LCID = uint16(set.LCID)
	p.Whitelisting = uint32(set.Whitelisting)
	p.NDR64, p.NDR64Set = set.NDR64, set.NDR64Set
	if err := p.Start(); err != nil {
		tb.Fatal(err)
	}
	// Start can turn NDR64 off, as randomPidInit does.
	return &rpc.Server{Handler: p, NDR64: p.NDR64, BTFN: set.BTFN}
}

// TestTheServerMatchesTheOracle feeds the PDUs of the C client to the Go
// server and compares every byte that it sends with what the C server sent.
func TestTheServerMatchesTheOracle(t *testing.T) {
	t.Parallel()
	names, err := oracle.Names()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rec, err := oracle.Read(name)
			if err != nil {
				t.Fatal(err)
			}
			srv := serverFor(t, rec)
			// The bind ack names the association group, which counts the
			// connections that the C server took before this one.
			group := binary.LittleEndian.Uint32(rec.PDUs[1].Bytes[rpc.HeaderSize+4:])
			conn := &replay{in: bytes.NewReader(side(rec, true))}
			if err := srv.Serve(conn, rpc.Conn{AssocGroup: group, Port: rec.Port}); err != nil {
				t.Fatal(err)
			}
			want := side(rec, false)
			got := conn.out.Bytes()
			for i, p := range splitPDUs(want) {
				if len(got) < len(p) {
					t.Fatalf("PDU %d: the server sent only %d more bytes", i, len(got))
				}
				if !bytes.Equal(got[:len(p)], p) {
					t.Fatalf("PDU %d:\n got %x\nwant %x", i, got[:len(p)], p)
				}
				got = got[len(p):]
			}
			if len(got) != 0 {
				t.Fatalf("the server sent %d more bytes: %x", len(got), got)
			}
		})
	}
}

// TestTheClientMatchesTheOracle sends the KMS requests of the recording with
// the Go client against the PDUs of the C server, and compares every byte
// that it sends with what the C client sent.
func TestTheClientMatchesTheOracle(t *testing.T) {
	t.Parallel()
	names, err := oracle.Names()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rec, err := oracle.Read(name)
			if err != nil {
				t.Fatal(err)
			}
			exchanges, err := rec.Exchanges()
			if err != nil {
				t.Fatal(err)
			}
			c := rpc.NewClient()
			for _, f := range []string{"-N0", "-B0"} {
				if strings.Contains(rec.Client, f) {
					if f == "-N0" {
						c.NDR64 = false
					} else {
						c.BTFN = false
					}
				}
			}
			conn := &replay{in: bytes.NewReader(side(rec, false))}
			s, err := c.Bind(conn)
			if err != nil {
				t.Fatalf("binding: %v, warnings %q", err, s.Warnings)
			}
			for i, e := range exchanges {
				resp, err := s.Send(e.Request)
				switch {
				case e.Response != nil:
					if err != nil || !bytes.Equal(resp, e.Response) {
						t.Fatalf("request %d: got %x and %v", i, resp, err)
					}
				default:
					var h kmsd.HRESULT
					if !errors.As(err, &h) || uint32(h) != e.Status {
						t.Fatalf("request %d: got %v, and the server sent 0x%08X", i, err, e.Status)
					}
				}
			}
			if len(s.Warnings) != 0 {
				t.Errorf("the client warned: %q", s.Warnings)
			}
			if got, want := conn.out.Bytes(), side(rec, true); !bytes.Equal(got, want) {
				t.Errorf("the client sent\n%x\nand the C client sent\n%x", got, want)
			}
		})
	}
}

func splitPDUs(b []byte) [][]byte {
	var out [][]byte
	for len(b) >= rpc.HeaderSize {
		n := int(binary.LittleEndian.Uint16(b[8:]))
		out = append(out, b[:n])
		b = b[n:]
	}
	return out
}

var _ io.ReadWriter = (*replay)(nil)
