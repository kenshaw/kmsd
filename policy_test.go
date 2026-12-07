package kmsd_test

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/kenshaw/kmsd"
	"github.com/kenshaw/kmsd/internal/oracle"
	"github.com/kenshaw/kmsd/kmd"
)

var (
	// windows is the application ID of Windows.
	windows = mustGUID("55c92734-d682-4d71-983e-d6ec3f16059f")
	// server2019 is the KMS ID of Windows Server 2019.
	server2019 = mustGUID("8449b1fb-f0ea-497a-99ab-66ca96e9a0f5")
	// epidForm is the form of an ePID that randomEPID makes.
	epidForm = regexp.MustCompile(`^\d{5}-\d{5}-\d{3}-\d{6}-03-\d{4,5}-\d{4,5}\.0000-\d{7}$`)
)

func mustGUID(s string) kmsd.GUID {
	g, err := kmsd.ParseGUID(s)
	if err != nil {
		panic(err)
	}
	return g
}

var now = time.Unix(1767225600, 0)

func newPolicy(t *testing.T, set func(*kmsd.Policy)) *kmsd.Policy {
	t.Helper()
	p := kmsd.NewPolicy(kmd.Default())
	p.RandomizationLevel = 0
	p.Now = func() time.Time { return now }
	p.Rand = oracle.Rand(0x11)
	if set != nil {
		set(p)
	}
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	return p
}

func request(set func(*kmsd.Request)) *kmsd.Request {
	r := &kmsd.Request{
		MajorVer:   6,
		AppID:      windows,
		KMSID:      server2019,
		NPolicy:    5,
		ClientTime: kmsd.FileTime(now),
	}
	if set != nil {
		set(r)
	}
	return r
}

// TestTheCountIsTwiceThePolicy checks the count of clients without a client
// list, which is what kmsd ports (D9).
func TestTheCountIsTwiceThePolicy(t *testing.T) {
	t.Parallel()
	p := newPolicy(t, nil)
	for _, c := range []struct {
		policy uint32
		want   uint32
		err    error
	}{
		{0, 1, nil},
		{1, 2, nil},
		{25, 50, nil},
		{1000, 2000, nil},
		{1001, 0, kmsd.ErrInvalidData},
		// The shift wraps in 32 bits, as the DWORD of kms.c does.
		{0x80000001, 2, nil},
	} {
		resp, err := p.Base(request(func(r *kmsd.Request) { r.NPolicy = c.policy }), nil, "")
		if !errors.Is(err, c.err) {
			t.Errorf("policy %d: got %v, and want %v", c.policy, err, c.err)
			continue
		}
		if err == nil && resp.Count != c.want {
			t.Errorf("policy %d: the count is %d, and want %d", c.policy, resp.Count, c.want)
		}
	}
}

func TestTheClientTimeIsChecked(t *testing.T) {
	t.Parallel()
	p := newPolicy(t, func(p *kmsd.Policy) { p.CheckClientTime = true })
	for _, c := range []struct {
		skew time.Duration
		err  error
	}{
		{0, nil},
		{4 * time.Hour, nil},
		{-4 * time.Hour, nil},
		{4*time.Hour + time.Second, kmsd.ErrTimestamp},
		{-5 * time.Hour, kmsd.ErrTimestamp},
	} {
		_, err := p.Base(request(func(r *kmsd.Request) { r.ClientTime = kmsd.FileTime(now.Add(c.skew)) }), nil, "")
		if !errors.Is(err, c.err) {
			t.Errorf("a skew of %v: got %v, and want %v", c.skew, err, c.err)
		}
	}
}

func TestTheWhitelistRefusesProducts(t *testing.T) {
	t.Parallel()
	db := kmd.Default()
	var preview kmsd.GUID
	for _, item := range db.KMSItems {
		if item.IsPreview || item.IsRetail {
			preview = item.GUID
			break
		}
	}
	if preview == (kmsd.GUID{}) {
		t.Fatal("the database holds no retail or preview product to test with")
	}
	unknown := mustGUID("11111111-2222-4333-8444-555555555555")
	for _, c := range []struct {
		level uint32
		req   *kmsd.Request
		err   error
	}{
		{0, request(func(r *kmsd.Request) { r.KMSID = unknown }), nil},
		{1, request(func(r *kmsd.Request) { r.KMSID = unknown }), kmsd.ErrProduct},
		{1, request(func(r *kmsd.Request) { r.AppID = unknown }), kmsd.ErrProduct},
		{1, request(nil), nil},
		{2, request(func(r *kmsd.Request) { r.KMSID = preview }), kmsd.ErrProduct},
		{2, request(func(r *kmsd.Request) { r.KMSID = unknown }), nil},
		{3, request(func(r *kmsd.Request) { r.KMSID = unknown }), kmsd.ErrProduct},
	} {
		p := newPolicy(t, func(p *kmsd.Policy) { p.Whitelisting = c.level })
		if _, err := p.Base(c.req, nil, ""); !errors.Is(err, c.err) {
			t.Errorf("level %d, KMS ID %v, application %v: got %v, and want %v", c.level, c.req.KMSID, c.req.AppID, err, c.err)
		}
	}
}

// TestTheConfiguredEPIDAndHWIDAreSent checks that an ePID and a HWID of the
// configuration reach a V6 response, and that a client reads them back.
func TestTheConfiguredEPIDAndHWIDAreSent(t *testing.T) {
	t.Parallel()
	hwid := [8]byte{1, 2, 3, 4, 5, 6, 7, 8}
	const epid = "06401-00206-271-392041-03-1033-17763.0000-2652018"
	p := newPolicy(t, func(p *kmsd.Policy) {
		p.EPIDs = []string{epid}
		p.HWIDs = []*[8]byte{&hwid}
	})
	base := request(nil)
	req, err := kmsd.NewRequestV6(base, oracle.Rand(0x22))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := p.Respond(req, "")
	if err != nil {
		t.Fatal(err)
	}
	r, got, res, err := kmsd.DecryptResponseV6(resp, req)
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK() {
		t.Errorf("the checks failed: %+v", res)
	}
	if r.EPID() != epid || got != hwid {
		t.Errorf("got the ePID %q and the HWID %x, and want %q and %x", r.EPID(), got, epid, hwid)
	}
}

func TestATooLongEPIDIsRefused(t *testing.T) {
	t.Parallel()
	p := kmsd.NewPolicy(kmd.Default())
	p.EPIDs = []string{string(bytes.Repeat([]byte("1"), kmsd.PIDBufferSize))}
	if err := p.Start(); !errors.Is(err, kmsd.ErrEPID) {
		t.Fatalf("got %v, and want ErrEPID", err)
	}
}

// TestRandomEPIDs checks the form of random ePIDs, and that level 1 picks a
// host build at start and agrees the NDR64 setting with it, as randomPidInit
// does.
func TestRandomEPIDs(t *testing.T) {
	t.Parallel()
	p := newPolicy(t, func(p *kmsd.Policy) { p.RandomizationLevel = 1 })
	for i, e := range p.EPIDs {
		if !epidForm.MatchString(e) {
			t.Errorf("CSVLK %d: the ePID %q has the wrong form", i, e)
		}
	}
	// Every rand is 0x11, so the build is index 17 % 6 = 5, Vista, which has
	// no NDR64.
	if p.HostBuild != 6002 || p.NDR64 {
		t.Errorf("got the build %d and NDR64 %v, and want 6002 and false", p.HostBuild, p.NDR64)
	}
	q := newPolicy(t, func(p *kmsd.Policy) {
		p.RandomizationLevel = 1
		p.NDR64, p.NDR64Set = true, true
	})
	if !q.NDR64 || q.HostBuild == 6002 || q.HostBuild == 7601 {
		t.Errorf("with NDR64 set: got the build %d and NDR64 %v", q.HostBuild, q.NDR64)
	}
	r := newPolicy(t, func(p *kmsd.Policy) {
		p.RandomizationLevel = 2
		p.HostBuild = 17763
		p.LCID = 1033
	})
	resp, err := r.Base(request(nil), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if e := resp.EPID(); !epidForm.MatchString(e) || !strings.Contains(e, "-03-1033-17763.0000-") {
		t.Errorf("level 2: the ePID %q has the wrong form", e)
	}
}

func TestGUIDRoundTrip(t *testing.T) {
	t.Parallel()
	const s = "55c92734-d682-4d71-983e-d6ec3f16059f"
	g, err := kmsd.ParseGUID("{" + s + "}")
	if err != nil {
		t.Fatal(err)
	}
	if g.String() != s || g[0] != 0x34 || g[4] != 0x82 || g[8] != 0x98 {
		t.Errorf("got %v with bytes %x", g, g[:])
	}
	for _, bad := range []string{"", "55c92734-d682-4d71-983e", "55c92734xd682-4d71-983e-d6ec3f16059f", "zzc92734-d682-4d71-983e-d6ec3f16059f"} {
		if _, err := kmsd.ParseGUID(bad); !errors.Is(err, kmsd.ErrGUID) {
			t.Errorf("ParseGUID(%q): got %v, and want ErrGUID", bad, err)
		}
	}
}

// FuzzRespond feeds any bytes to the policy, which must never panic (D15).
func FuzzRespond(f *testing.F) {
	names, _ := oracle.Names()
	for _, name := range names {
		rec, err := oracle.Read(name)
		if err != nil {
			f.Fatal(err)
		}
		exchanges, _ := rec.Exchanges()
		for _, e := range exchanges {
			f.Add(e.Request)
		}
	}
	p := kmsd.NewPolicy(kmd.Default())
	p.RandomizationLevel = 2
	p.CheckClientTime = true
	p.Whitelisting = 3
	p.Now = func() time.Time { return now }
	p.Rand = oracle.Rand(0x11)
	if err := p.Start(); err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, req []byte) {
		resp, err := p.Respond(req, "")
		if err == nil && len(resp) > kmsd.MaxResponseSize {
			t.Fatalf("a response of %d bytes is larger than the largest", len(resp))
		}
	})
}

// FuzzDecryptResponse feeds any response to the readers of the client,
// which must never panic (D15).
func FuzzDecryptResponse(f *testing.F) {
	names, _ := oracle.Names()
	var reqs [][]byte
	for _, name := range names {
		rec, err := oracle.Read(name)
		if err != nil {
			f.Fatal(err)
		}
		exchanges, _ := rec.Exchanges()
		for _, e := range exchanges {
			if e.Response != nil {
				f.Add(e.Response, uint8(len(reqs)))
				reqs = append(reqs, e.Request)
			}
		}
	}
	f.Fuzz(func(t *testing.T, resp []byte, n uint8) {
		req := reqs[int(n)%len(reqs)]
		_, _, _ = kmsd.DecryptResponseV4(resp, req)
		_, _, _, _ = kmsd.DecryptResponseV6(resp, req)
	})
}
