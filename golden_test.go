package kmsd_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/kenshaw/kmsd"
	"github.com/kenshaw/kmsd/internal/oracle"
	"github.com/kenshaw/kmsd/kmd"
)

// policyFor returns a policy set as the C server of the recording was: the
// embedded database, the flags of vlmcsd that change a response, and the
// fixed clock and random numbers.
func policyFor(t *testing.T, rec *oracle.Recording) *kmsd.Policy {
	t.Helper()
	set, err := rec.Settings()
	if err != nil {
		t.Fatal(err)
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
		t.Fatal(err)
	}
	return p
}

// TestTheResponsesMatchTheOracle answers every request that the C client
// sent with the Go policy, and compares the answer with the bytes of the C
// server, for each version and each scenario.
func TestTheResponsesMatchTheOracle(t *testing.T) {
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
			if len(exchanges) == 0 {
				t.Fatal("the recording holds no request")
			}
			p := policyFor(t, rec)
			for i, e := range exchanges {
				got, err := p.Respond(e.Request, "127.0.0.1")
				if e.Response == nil {
					var h kmsd.HRESULT
					if !errors.As(err, &h) || uint32(h) != e.Status {
						t.Errorf("request %d: got %x and %v, and the C server sent the status 0x%08X", i, got, err, e.Status)
					}
					continue
				}
				if err != nil {
					t.Fatalf("request %d: %v", i, err)
				}
				if !bytes.Equal(got, e.Response) {
					t.Errorf("request %d:\n got %x\nwant %x", i, got, e.Response)
				}
			}
		})
	}
}

// TestTheRequestsMatchTheOracle builds each request of the C client again
// from its base request, with the fixed random numbers of the client, and
// checks the response of the C server as the client does.
func TestTheRequestsMatchTheOracle(t *testing.T) {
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
			for i, e := range exchanges {
				major := binary.LittleEndian.Uint16(e.Request[2:])
				var got []byte
				switch major {
				case 4:
					var base kmsd.Request
					if err := base.UnmarshalBinary(e.Request); err != nil {
						t.Fatal(err)
					}
					got = kmsd.NewRequestV4(&base)
				case 5, 6:
					base := decryptRequest(t, e.Request)
					if got, err = kmsd.NewRequestV6(base, oracle.Rand(rec.ClientRand)); err != nil {
						t.Fatal(err)
					}
				default:
					continue
				}
				if !bytes.Equal(got, e.Request) {
					t.Errorf("request %d:\n got %x\nwant %x", i, got, e.Request)
				}
				if e.Response == nil {
					continue
				}
				var res kmsd.Result
				if major == 4 {
					_, res, err = kmsd.DecryptResponseV4(e.Response, e.Request)
				} else {
					_, _, res, err = kmsd.DecryptResponseV6(e.Response, e.Request)
				}
				if err != nil {
					t.Fatalf("request %d: %v", i, err)
				}
				if !res.OK() {
					t.Errorf("request %d: the checks of the response failed: %+v", i, res)
				}
			}
		})
	}
}

// decryptRequest recovers the base request of a V5 or V6 request. Only a
// test needs it: the server decrypts inside Respond.
func decryptRequest(t *testing.T, req []byte) *kmsd.Request {
	t.Helper()
	base, err := kmsd.DecryptRequestV6(req)
	if err != nil {
		t.Fatal(err)
	}
	return base
}
