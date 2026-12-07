package rpc_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/kenshaw/kmsd"
	"github.com/kenshaw/kmsd/internal/oracle"
	"github.com/kenshaw/kmsd/rpc"
)

// firstBind returns the bind of the C client in the v6 recording.
func firstBind(t *testing.T) []byte {
	t.Helper()
	rec, err := oracle.Read("v6")
	if err != nil {
		t.Fatal(err)
	}
	return rec.PDUs[0].Bytes
}

func newServer(t *testing.T) *rpc.Server {
	t.Helper()
	rec, err := oracle.Read("v6")
	if err != nil {
		t.Fatal(err)
	}
	srv := serverFor(t, rec)
	return srv
}

// TestAnUnknownContextIsAFault sends a request on a context that the bind
// did not make. The server answers with a fault, as SendError does.
func TestAnUnknownContextIsAFault(t *testing.T) {
	t.Parallel()
	req := make([]byte, rpc.HeaderSize+16+kmsd.RequestV4Size)
	copy(req, firstBind(t)[:rpc.HeaderSize])
	req[2] = rpc.PTRequest
	binary.LittleEndian.PutUint16(req[8:], uint16(len(req)))
	binary.LittleEndian.PutUint32(req[12:], 7)
	binary.LittleEndian.PutUint16(req[rpc.HeaderSize+4:], 9)
	conn := &replay{in: bytes.NewReader(append(firstBind(t), req...))}
	if err := newServer(t).Serve(conn, rpc.Conn{Port: "1688"}); err != nil {
		t.Fatal(err)
	}
	pdus := splitPDUs(conn.out.Bytes())
	if len(pdus) != 2 {
		t.Fatalf("got %d PDUs, and want a bind ack and a fault", len(pdus))
	}
	f := pdus[1]
	if len(f) != 32 || f[2] != rpc.PTFault || f[3] != rpc.PFFirst|rpc.PFLast|rpc.PFNotExec ||
		binary.LittleEndian.Uint32(f[12:]) != 2 || binary.LittleEndian.Uint32(f[24:]) != 0x1c010003 {
		t.Fatalf("the fault is %x", f)
	}
}

// TestTheServerCloses checks each input on which rpcServer closes the
// connection without an answer.
func TestTheServerCloses(t *testing.T) {
	t.Parallel()
	bind := firstBind(t)
	for _, c := range []struct {
		name string
		pdu  func() []byte
	}{
		{"an unknown packet type", func() []byte { b := bytes.Clone(bind); b[2] = 5; return b }},
		{"a PDU that is too long", func() []byte {
			b := make([]byte, rpc.HeaderSize+rpc.MaxRequestBody+1)
			copy(b, bind[:rpc.HeaderSize])
			binary.LittleEndian.PutUint16(b[8:], uint16(len(b)))
			return b
		}},
		{"a length shorter than the header", func() []byte {
			b := bytes.Clone(bind[:rpc.HeaderSize])
			binary.LittleEndian.PutUint16(b[8:], 4)
			return b
		}},
		{"a bind with more contexts than bytes", func() []byte {
			b := bytes.Clone(bind)
			binary.LittleEndian.PutUint32(b[rpc.HeaderSize+8:], 0xffffffff)
			return b
		}},
	} {
		conn := &replay{in: bytes.NewReader(c.pdu())}
		if err := newServer(t).Serve(conn, rpc.Conn{Port: "1688"}); !errors.Is(err, rpc.ErrClosed) {
			t.Errorf("%s: got %v, and want ErrClosed", c.name, err)
		}
		if conn.out.Len() != 0 {
			t.Errorf("%s: the server answered %x", c.name, conn.out.Bytes())
		}
	}
}

// TestDisconnectImmediately checks that the server closes the connection
// after the first response when it is set.
func TestDisconnectImmediately(t *testing.T) {
	t.Parallel()
	rec, err := oracle.Read("v6")
	if err != nil {
		t.Fatal(err)
	}
	srv := serverFor(t, rec)
	srv.DisconnectImmediately = true
	conn := &replay{in: bytes.NewReader(side(rec, true))}
	if err := srv.Serve(conn, rpc.Conn{Port: rec.Port}); err != nil {
		t.Fatal(err)
	}
	pdus := splitPDUs(conn.out.Bytes())
	if n := len(pdus); n != 3 || pdus[n-1][2] != rpc.PTResponse {
		t.Fatalf("got %d PDUs, and want the bind ack, the alter-context ack and one response", n)
	}
}

// FuzzServe feeds any bytes to the server, which must never panic (D15).
func FuzzServe(f *testing.F) {
	names, _ := oracle.Names()
	for _, name := range names {
		rec, err := oracle.Read(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(side(rec, true))
	}
	rec, err := oracle.Read("v6")
	if err != nil {
		f.Fatal(err)
	}
	srv := serverFor(f, rec)
	f.Fuzz(func(t *testing.T, in []byte) {
		_ = srv.Serve(&replay{in: bytes.NewReader(in)}, rpc.Conn{Port: "1688"})
	})
}

// FuzzClient feeds any answer of a server to the client, which must never
// panic (D15).
func FuzzClient(f *testing.F) {
	names, _ := oracle.Names()
	for _, name := range names {
		rec, err := oracle.Read(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(side(rec, false))
	}
	req := make([]byte, kmsd.RequestV6Size)
	f.Fuzz(func(t *testing.T, in []byte) {
		s, err := rpc.NewClient().Bind(&replay{in: bytes.NewReader(in)})
		if err != nil {
			return
		}
		for range 2 {
			if _, err := s.Send(req); err != nil {
				return
			}
		}
	})
}
