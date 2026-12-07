package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/kenshaw/kmsd"
)

// Error is an error of the command.
type Error string

// Error satisfies the error interface.
func (err Error) Error() string { return string(err) }

// Errors.
const (
	// ErrINI is the error for a line of the INI file that kmsd cannot read.
	ErrINI Error = "the INI file is wrong"
	// ErrDropped is the error for a setting of vlmcsd that kmsd drops.
	ErrDropped Error = "kmsd drops this setting of vlmcsd (D8)"
	// ErrSetting is the error for a value that is out of range.
	ErrSetting Error = "the setting is out of range"
)

// config holds every setting of the server. The defaults are those of
// vlmcsd, from shared_globals.c, and those of D11 and D15.
type config struct {
	// INI is the path of the INI file, the -i of vlmcsd.
	INI string
	// Listen are the addresses to listen on, the Listen key of vlmcsd.
	Listen []string
	// Port is the port of an address in Listen that names none.
	Port int
	// KMSData is the path of a product database that replaces the embedded
	// one, the KmsData key.
	KMSData string
	// EPIDs are the ePIDs and HWIDs by the INI name of their CSVLK, such as
	// "Windows=06401-00206-...-2962018/3A1C049600B60076".
	EPIDs []string
	// RandomizationLevel, LCID and HostBuild change the ePIDs.
	RandomizationLevel int
	LCID               int
	HostBuild          int
	// Whitelisting is the WhiteListingLevel key.
	Whitelisting int
	// CheckClientTime is the CheckClientTime key.
	CheckClientTime bool
	// MaxWorkers is the MaxWorkers key. 0 means no limit.
	MaxWorkers int
	// MaxConnsPerIP is the limit of D15 for one address. 0 means no limit.
	MaxConnsPerIP int
	// Timeout is the ConnectionTimeout key.
	Timeout time.Duration
	// DisconnectImmediately is the DisconnectClientsImmediately key.
	DisconnectImmediately bool
	// NDR64 and BTFN are the UseNDR64 and UseBTFN keys. ndr64Set is true
	// when a setting named NDR64.
	NDR64, BTFN bool
	ndr64Set    bool
	// ActivationInterval and RenewalInterval are time spans.
	ActivationInterval, RenewalInterval time.Duration
	// PublicIPProtection is the PublicIPProtectionLevel key.
	PublicIPProtection int
	// Verbose logs at the debug level, the LogVerbose key.
	Verbose bool
	// OpsListen is the address of the operations port (D11).
	OpsListen string
	// DrainTimeout is the time that a shutdown waits for open connections.
	DrainTimeout time.Duration
}

// newConfig returns the defaults.
func newConfig() *config {
	return &config{
		Port:               1688,
		RandomizationLevel: 1,
		Timeout:            30 * time.Second,
		NDR64:              true,
		BTFN:               true,
		ActivationInterval: kmsd.DefaultActivationInterval * time.Minute,
		RenewalInterval:    kmsd.DefaultRenewalInterval * time.Minute,
		OpsListen:          ":9688",
		DrainTimeout:       10 * time.Second,
	}
}

// iniKey describes one key of vlmcsd.ini, from IniFileParameterList in
// vlmcsd.c.
type iniKey struct {
	set func(c *config, v string) error
	// dropped names the reason when kmsd drops the key.
	dropped string
}

// iniKeys are the keys of vlmcsd.ini. A key is matched in any case.
var iniKeys = map[string]iniKey{
	"listen":                       {set: func(c *config, v string) error { c.Listen = append(c.Listen, v); return nil }},
	"port":                         {set: func(c *config, v string) error { return setInt(&c.Port, v, 1, 65535) }},
	"kmsdata":                      {set: func(c *config, v string) error { c.KMSData = v; return nil }},
	"randomizationlevel":           {set: func(c *config, v string) error { return setInt(&c.RandomizationLevel, v, 0, 2) }},
	"lcid":                         {set: func(c *config, v string) error { return setInt(&c.LCID, v, 0, 32767) }},
	"hostbuild":                    {set: func(c *config, v string) error { return setInt(&c.HostBuild, v, 0, 65535) }},
	"whitelistinglevel":            {set: func(c *config, v string) error { return setInt(&c.Whitelisting, v, 0, 3) }},
	"checkclienttime":              {set: func(c *config, v string) error { return setBool(&c.CheckClientTime, v) }},
	"maxworkers":                   {set: func(c *config, v string) error { return setInt(&c.MaxWorkers, v, 1, 1<<31-1) }},
	"connectiontimeout":            {set: func(c *config, v string) error { return setSeconds(&c.Timeout, v) }},
	"disconnectclientsimmediately": {set: func(c *config, v string) error { return setBool(&c.DisconnectImmediately, v) }},
	"usendr64": {set: func(c *config, v string) error {
		c.ndr64Set = true
		return setBool(&c.NDR64, v)
	}},
	"usebtfn":                 {set: func(c *config, v string) error { return setBool(&c.BTFN, v) }},
	"activationinterval":      {set: func(c *config, v string) error { return setSpan(&c.ActivationInterval, v) }},
	"renewalinterval":         {set: func(c *config, v string) error { return setSpan(&c.RenewalInterval, v) }},
	"publicipprotectionlevel": {set: func(c *config, v string) error { return setInt(&c.PublicIPProtection, v, 0, 3) }},
	"logverbose":              {set: func(c *config, v string) error { return setBool(&c.Verbose, v) }},
	"vpn":                     {dropped: "the Pod has a network, and there is no TAP adapter"},
	"startempty":              {dropped: "kmsd keeps no client list (D9)"},
	"maintainclients":         {dropped: "kmsd keeps no client list (D9)"},
	"freebind":                {dropped: "a Pod binds the addresses that it has"},
	"pidfile":                 {dropped: "the process runs in the foreground and writes no pid file"},
	"logfile":                 {dropped: "kmsd logs JSON to standard error"},
	"logdateandtime":          {dropped: "every JSON log line holds its time"},
	"user":                    {dropped: "the security context sets the user"},
	"group":                   {dropped: "the security context sets the group"},
	"exitlevel":               {dropped: "kmsd exits on every error at start"},
}

// readINI reads an INI file in the format of vlmcsd.ini into c. A line is a
// key, an equals sign and a value, or a comment that starts with a
// semicolon or a hash. Any other key names a CSVLK and sets its ePID and
// HWID. build checks it against the database, which the INI file can name,
// so a key that is neither a setting nor a CSVLK fails there. A key that
// kmsd drops is an error here (D10).
func (c *config) readINI(r io.Reader) error {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 0, 4096), maxINILine)
	for n := 1; s.Scan(); n++ {
		line := strings.TrimSpace(s.Text())
		if line == "" || line[0] == ';' || line[0] == '#' {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || key == "" || strings.ContainsFunc(key, unicode.IsSpace) {
			return fmt.Errorf("reading line %d: '=' is needed after the key: %w", n, ErrINI)
		}
		if value == "" {
			return fmt.Errorf("reading line %d: the value after '=' is missing: %w", n, ErrINI)
		}
		if k, ok := iniKeys[strings.ToLower(key)]; ok {
			if k.dropped != "" {
				return fmt.Errorf("reading line %d: the key %s: %s: %w", n, key, k.dropped, ErrDropped)
			}
			if err := k.set(c, value); err != nil {
				return fmt.Errorf("reading line %d, the key %s: %w", n, key, err)
			}
			continue
		}
		c.EPIDs = append(c.EPIDs, key+"="+value)
	}
	if err := s.Err(); err != nil {
		return fmt.Errorf("reading the INI file: %w", err)
	}
	return nil
}

// maxINILine is the longest line of the INI file that kmsd reads (D15).
const maxINILine = 4096

// epid is the ePID and HWID of one CSVLK.
type epid struct {
	index int
	epid  string
	hwid  *[8]byte
}

// parseEPID reads "<csvlk>=<ePID>[/<HWID>]", as the -a of vlmcsd and a CSVLK
// line of the INI file read it. The ePID ends at the first space, control
// character or slash. The HWID is 16 hex digits, and hex2bin in helpers.c
// skips any other character between them.
func parseEPID(s string, csvlks []string) (epid, error) {
	name, rest, ok := strings.Cut(s, "=")
	name, rest = strings.TrimSpace(name), strings.TrimSpace(rest)
	if !ok {
		return epid{}, fmt.Errorf("reading the ePID %q: '=' is needed after the CSVLK: %w", s, ErrSetting)
	}
	e := epid{index: -1}
	for i, c := range csvlks {
		if strings.EqualFold(c, name) {
			e.index = i
		}
	}
	if e.index < 0 {
		return epid{}, fmt.Errorf("reading %q: %s is neither a setting nor a CSVLK of the database: %w", s, name, ErrSetting)
	}
	end := strings.IndexFunc(rest, func(r rune) bool { return r <= ' ' || r == '/' })
	if end < 0 {
		end = len(rest)
	}
	e.epid = rest[:end]
	if e.epid == "" || len([]rune(e.epid)) >= kmsd.PIDBufferSize {
		return epid{}, fmt.Errorf("reading the ePID %q: it is empty or longer than 63 characters: %w", s, ErrSetting)
	}
	rest = strings.TrimSpace(rest[end:])
	if h, ok := strings.CutPrefix(rest, "/"); ok {
		var digits []byte
		for _, r := range h {
			if strings.ContainsRune("0123456789abcdefABCDEF", r) && len(digits) < 16 {
				digits = append(digits, byte(r))
			}
		}
		if len(digits) != 16 {
			return epid{}, fmt.Errorf("reading the HWID of %q: it is not 16 hex digits: %w", s, ErrSetting)
		}
		var hw [8]byte
		if _, err := hex.Decode(hw[:], digits); err != nil {
			return epid{}, fmt.Errorf("reading the HWID of %q: %w", s, ErrSetting)
		}
		e.hwid = &hw
	}
	return e, nil
}

func setInt(dst *int, v string, lo, hi int) error {
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		return fmt.Errorf("reading %q: it must be an integer from %d to %d: %w", v, lo, hi, ErrSetting)
	}
	*dst = n
	return nil
}

// setBool reads a value as getArgumentBool in helpers.c does: a value that
// starts with true, on, yes or 1, or with false, off, no or 0, in any case.
func setBool(dst *bool, v string) error {
	l := strings.ToLower(v)
	for _, p := range []string{"true", "on", "yes", "1"} {
		if strings.HasPrefix(l, p) {
			*dst = true
			return nil
		}
	}
	for _, p := range []string{"false", "off", "no", "0"} {
		if strings.HasPrefix(l, p) {
			*dst = false
			return nil
		}
	}
	return fmt.Errorf("reading %q: it must be true, on, yes, 1, false, off, no or 0: %w", v, ErrSetting)
}

// setSeconds reads the ConnectionTimeout key, from 1 to 600 seconds, as
// vlmcsd reads it.
func setSeconds(dst *time.Duration, v string) error {
	var n int
	if err := setInt(&n, v, 1, 600); err != nil {
		return err
	}
	*dst = time.Duration(n) * time.Second
	return nil
}

// setSpan reads a time span as timeSpanString2Minutes in helpers.c does: an
// integer and an optional unit, w, d, h, m or s. No unit means minutes. The
// result is in whole minutes and at least 1 second, so a span of less than
// one minute is refused.
func setSpan(dst *time.Duration, v string) error {
	d, err := parseSpan(v)
	if err != nil {
		return err
	}
	*dst = d
	return nil
}

func parseSpan(v string) (time.Duration, error) {
	i := len(v) - len(strings.TrimLeft(v, "+-0123456789"))
	n, err := strconv.ParseInt(v[:i], 10, 64)
	unit := strings.ToLower(v[i:])
	if err != nil || len(unit) > 1 {
		return 0, fmt.Errorf("reading the time span %q: %w", v, ErrSetting)
	}
	var mul int64
	switch unit {
	case "w":
		mul = 7 * 24 * 60 * 60
	case "d":
		mul = 24 * 60 * 60
	case "h":
		mul = 60 * 60
	case "", "m":
		mul = 60
	case "s":
		mul = 1
	default:
		return 0, fmt.Errorf("reading the time span %q: the unit is not w, d, h, m or s: %w", v, ErrSetting)
	}
	secs := max(n*mul, 1)
	minutes := (secs & 0xffffffff) / 60
	if minutes == 0 || n > 1<<40 {
		return 0, fmt.Errorf("reading the time span %q: it is shorter than one minute or too long: %w", v, ErrSetting)
	}
	return time.Duration(minutes) * time.Minute, nil
}
