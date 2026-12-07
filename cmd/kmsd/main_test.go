package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// sample is an INI file in the format of vlmcsd.ini, with every key that
// kmsd ports.
const sample = `; a comment
# another comment
Listen = 127.0.0.1:1688
listen = [::1]:1688
Port = 1689
RandomizationLevel = 2
LCID = 1033
HostBuild = 17763
WhiteListingLevel = 3
CheckClientTime = yes
MaxWorkers = 10
ConnectionTimeout = 45
DisconnectClientsImmediately = on
UseNDR64 = false
UseBTFN = 0
ActivationInterval = 3h
RenewalInterval = 2d
PublicIPProtectionLevel = 2
LogVerbose = true
Windows = 06401-00206-271-392041-03-1033-17763.0000-2652018 / 01 02 03 04 05 06 07 08
`

func TestTheINIFileReads(t *testing.T) {
	t.Parallel()
	c := newConfig()
	if err := c.readINI(strings.NewReader(sample)); err != nil {
		t.Fatal(err)
	}
	if len(c.Listen) != 2 || c.Port != 1689 || c.RandomizationLevel != 2 || c.LCID != 1033 ||
		c.HostBuild != 17763 || c.Whitelisting != 3 || !c.CheckClientTime || c.MaxWorkers != 10 ||
		c.Timeout != 45*time.Second || !c.DisconnectImmediately || c.NDR64 || !c.ndr64Set || c.BTFN ||
		c.ActivationInterval != 3*time.Hour || c.RenewalInterval != 48*time.Hour ||
		c.PublicIPProtection != 2 || !c.Verbose || len(c.EPIDs) != 1 {
		t.Fatalf("the settings are %+v", c)
	}
	e, err := parseEPID(c.EPIDs[0], []string{"Windows"})
	if err != nil {
		t.Fatal(err)
	}
	if e.epid != "06401-00206-271-392041-03-1033-17763.0000-2652018" || *e.hwid != [8]byte{1, 2, 3, 4, 5, 6, 7, 8} {
		t.Errorf("got the ePID %q and the HWID %x", e.epid, *e.hwid)
	}
}

func TestTheINIFileRefuses(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		line string
		err  error
	}{
		{"MaintainClients = 1", ErrDropped},
		{"PIDFile = /run/vlmcsd.pid", ErrDropped},
		{"user = nobody", ErrDropped},
		{"LogFile = /var/log/vlmcsd.log", ErrDropped},
		{"VPN = tap0", ErrDropped},
		{"RandomizationLevel = 3", ErrSetting},
		{"CheckClientTime = maybe", ErrSetting},
		{"RenewalInterval = 30s", ErrSetting},
		{"Listen", ErrINI},
		{"Listen =", ErrINI},
		{"Two Words = 1", ErrINI},
	} {
		if err := newConfig().readINI(strings.NewReader(c.line)); !errors.Is(err, c.err) {
			t.Errorf("%q: got %v, and want %v", c.line, err, c.err)
		}
	}
}

func TestParseSpan(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]time.Duration{
		"30":   30 * time.Minute,
		"2h":   2 * time.Hour,
		"7d":   7 * 24 * time.Hour,
		"1w":   7 * 24 * time.Hour,
		"90s":  time.Minute,
		"5M":   5 * time.Minute,
		"30s":  0,
		"0":    0,
		"5x":   0,
		"1hh":  0,
		"":     0,
		"h":    0,
		"-5":   0,
		"1e99": 0,
	} {
		got, err := parseSpan(in)
		if want == 0 {
			if err == nil {
				t.Errorf("parseSpan(%q) = %v, and want an error", in, got)
			}
			continue
		}
		if err != nil || got != want {
			t.Errorf("parseSpan(%q) = %v and %v, and want %v", in, got, err, want)
		}
	}
}

func TestParseEPID(t *testing.T) {
	t.Parallel()
	csvlks := []string{"Windows", "Office2010"}
	e, err := parseEPID("office2010=abc", csvlks)
	if err != nil || e.index != 1 || e.epid != "abc" || e.hwid != nil {
		t.Errorf("got %+v and %v", e, err)
	}
	for _, bad := range []string{"Windows", "Nothing=abc", "Windows=", "Windows=abc/12", "Windows=" + strings.Repeat("1", 64)} {
		if _, err := parseEPID(bad, csvlks); !errors.Is(err, ErrSetting) {
			t.Errorf("parseEPID(%q): got %v, and want ErrSetting", bad, err)
		}
	}
}

func TestIniPath(t *testing.T) {
	t.Parallel()
	env := func(v string) func(string) string { return func(string) string { return v } }
	for _, c := range []struct {
		args []string
		env  string
		want string
	}{
		{nil, "", ""},
		{nil, "/e.ini", "/e.ini"},
		{[]string{"-i", "/a.ini"}, "/e.ini", "/a.ini"},
		{[]string{"--ini", "/a.ini"}, "", "/a.ini"},
		{[]string{"--ini=/a.ini"}, "", "/a.ini"},
		{[]string{"-i/a.ini"}, "", "/a.ini"},
		{[]string{"--", "-i", "/a.ini"}, "", ""},
	} {
		if got := iniPath(c.args, env(c.env)); got != c.want {
			t.Errorf("iniPath(%q, %q) = %q, and want %q", c.args, c.env, got, c.want)
		}
	}
}

// TestTheOrderOfTheSettings checks D10: a flag wins over the environment,
// the environment wins over the INI file, and the INI file wins over the
// default.
func TestTheOrderOfTheSettings(t *testing.T) {
	ini := filepath.Join(t.TempDir(), "vlmcsd.ini")
	if err := os.WriteFile(ini, []byte("RandomizationLevel = 0\nLCID = 1033\nHostBuild = 9600\nListen = 127.0.0.1:1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KMSD_LCID", "1049")
	t.Setenv("KMSD_HOST_BUILD", "14393")
	var got *config
	err := runMain(t.Context(), []string{"-i", ini, "--host-build", "17763"}, os.Getenv, func(_ context.Context, c *config) error {
		got = c
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.RandomizationLevel != 0 || got.LCID != 1049 || got.HostBuild != 17763 || got.Timeout != 30*time.Second ||
		len(got.Listen) != 1 || got.Listen[0] != "127.0.0.1:1" {
		t.Fatalf("the settings are %+v", got)
	}
}

// TestTheServerRunsAndStops runs the whole command on free ports and stops
// it, as SIGTERM does.
func TestTheServerRunsAndStops(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- runMain(ctx, []string{"-L", "127.0.0.1:0", "--ops-listen", "127.0.0.1:0", "-a", "Windows=1-2-3"}, func(string) string { return "" }, run)
	}()
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the server did not stop")
	}
}

func TestTheOperationsPort(t *testing.T) {
	t.Parallel()
	ready := false
	m := newMetrics()
	m.requests.inc("6", `a "quoted" product`, "ok")
	h := opsHandler(func() bool { return ready }, m)
	get := func(path string) (int, string) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		b, _ := io.ReadAll(rec.Body)
		return rec.Code, string(b)
	}
	if code, _ := get("/healthz"); code != http.StatusOK {
		t.Errorf("/healthz answered %d", code)
	}
	if code, _ := get("/readyz"); code != http.StatusServiceUnavailable {
		t.Errorf("/readyz answered %d before the server was ready", code)
	}
	ready = true
	if code, _ := get("/readyz"); code != http.StatusOK {
		t.Errorf("/readyz answered %d when the server was ready", code)
	}
	_, body := get("/metrics")
	for _, want := range []string{
		`kmsd_requests_total{version="6",product="a \"quoted\" product",result="ok"} 1`,
		"# TYPE kmsd_connections_open gauge",
		`kmsd_refused_total{limit="per_ip"} 0`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/metrics does not hold %q:\n%s", want, body)
		}
	}
}

func TestTheChecksRefuse(t *testing.T) {
	t.Parallel()
	for _, set := range []func(*config){
		func(c *config) { c.PublicIPProtection = 1 },
		func(c *config) { c.Port = 0 },
		func(c *config) { c.RandomizationLevel = 5 },
		func(c *config) { c.Timeout = 0 },
	} {
		c := newConfig()
		set(c)
		if err := c.check(); err == nil {
			t.Errorf("the settings %+v were accepted", c)
		}
	}
}

// FuzzReadINI feeds any file to the INI reader, which must never panic
// (D15).
func FuzzReadINI(f *testing.F) {
	f.Add([]byte(sample))
	f.Add([]byte("Listen=\n=\n;\n[x]\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		c := newConfig()
		if err := c.readINI(strings.NewReader(string(b))); err == nil {
			for _, e := range c.EPIDs {
				_, _ = parseEPID(e, []string{"Windows"})
			}
		}
	})
}
