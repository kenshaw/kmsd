// Command kmsd is a KMS server. It answers the activation requests of
// Windows and Office clients on TCP port 1688, and serves health, readiness
// and metrics on a second port. It is the vlmcsd of the reference commit,
// ported to Go to run as a container on Kubernetes (D1, D3).
//
// A setting comes from a flag, from the environment variable KMSD_ and the
// name of the flag, or from an INI file in the format of vlmcsd.ini, in that
// order (D10).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/xo/ox"

	"github.com/kenshaw/kmsd"
	"github.com/kenshaw/kmsd/kmd"
	"github.com/kenshaw/kmsd/rpc"
	"github.com/kenshaw/kmsd/server"
)

// version is set by the build, with -ldflags "-X main.version=v1.0.0".
var version = "0.0.0-dev"

func main() {
	if err := runMain(context.Background(), os.Args[1:], os.Getenv, run); err != nil {
		fmt.Fprintln(os.Stderr, "kmsd:", err)
		os.Exit(1)
	}
}

// runMain reads the settings and calls start with them. main passes run,
// which runs the server until ctx ends or a signal arrives.
func runMain(ctx context.Context, args []string, getenv func(string) string, start func(context.Context, *config) error) error {
	cfg := newConfig()
	cfg.INI = iniPath(args, getenv)
	if cfg.INI != "" {
		f, err := os.Open(cfg.INI)
		if err != nil {
			return fmt.Errorf("opening the INI file: %w", err)
		}
		err = cfg.readINI(f)
		_ = f.Close()
		if err != nil {
			return fmt.Errorf("reading %s: %w", cfg.INI, err)
		}
	}
	iniListen, iniEPIDs := cfg.Listen, cfg.EPIDs
	cfg.Listen, cfg.EPIDs = nil, nil
	var activation, renewal string
	var ndr64Set bool
	return ox.RunError(ctx,
		ox.Usage("kmsd", "a KMS server"),
		ox.VersionString(version),
		ox.Defaults(),
		ox.EnvPrefix("KMSD"),
		ox.Args(args...),
		ox.Flags().
			String("ini", "an INI file in the format of vlmcsd.ini", ox.Short("i"), ox.Bind(&cfg.INI)).
			Slice("listen", "an address to listen on, as host:port (default: :1688)", ox.Short("L"), ox.Bind(&cfg.Listen)).
			Int("listen-port", "the port of an address that names none (default: 1688)", ox.Short("P"), ox.Bind(&cfg.Port)).
			String("kms-data", "a product database that replaces the embedded one", ox.Short("j"), ox.Bind(&cfg.KMSData)).
			Slice("epid", "an ePID for a CSVLK, as csvlk=epid[/hwid]", ox.Short("a"), ox.Bind(&cfg.EPIDs)).
			Int("randomization-level", "0 for fixed ePIDs, 1 for random ones made at start, 2 for random ones in each response (default: 1)", ox.Short("r"), ox.Bind(&cfg.RandomizationLevel)).
			Int("lcid", "the language of a random ePID, 0 for random", ox.Short("C"), ox.Bind(&cfg.LCID)).
			Int("host-build", "the Windows build of a random ePID, 0 for random", ox.Short("H"), ox.Bind(&cfg.HostBuild)).
			Int("whitelisting-level", "1 refuses unknown products, 2 refuses retail and preview products, 3 both", ox.Short("K"), ox.Bind(&cfg.Whitelisting)).
			Bool("check-client-time", "refuse a client whose time differs by more than 4 hours", ox.Short("c"), ox.Bind(&cfg.CheckClientTime)).
			Int("max-workers", "the count of connections to serve at once, 0 for no limit", ox.Short("m"), ox.Bind(&cfg.MaxWorkers)).
			Int("max-conns-per-ip", "the count of connections from one address, 0 for no limit", ox.Bind(&cfg.MaxConnsPerIP)).
			Duration("timeout", "the time a connection can be idle (default: 30s)", ox.Short("t"), ox.Bind(&cfg.Timeout)).
			Bool("disconnect-immediately", "close a connection after its first response", ox.Short("d"), ox.Bind(&cfg.DisconnectImmediately)).
			Bool("ndr64", "accept the NDR64 transfer syntax (default: true)", ox.Short("N"), ox.BindSet(&cfg.NDR64, &ndr64Set)).
			Bool("btfn", "answer bind time feature negotiation (default: true)", ox.Short("B"), ox.Bind(&cfg.BTFN)).
			String("activation-interval", "the retry interval for a client, such as 2h (default: 2h)", ox.Short("A"), ox.Bind(&activation)).
			String("renewal-interval", "the renewal interval for a client, such as 7d (default: 7d)", ox.Short("R"), ox.Bind(&renewal)).
			Int("public-ip-protection", "2 closes connections from public addresses", ox.Short("o"), ox.Bind(&cfg.PublicIPProtection)).
			Bool("verbose", "log at the debug level", ox.Bind(&cfg.Verbose)).
			String("ops-listen", "the address of the operations port (default: :9688)", ox.Bind(&cfg.OpsListen)).
			Duration("drain-timeout", "the time a shutdown waits for open connections (default: 10s)", ox.Bind(&cfg.DrainTimeout)),
		ox.ValidArgs(0, 0),
		ox.Exec(func(ctx context.Context) error {
			if len(cfg.Listen) == 0 {
				cfg.Listen = iniListen
			}
			if len(cfg.EPIDs) == 0 {
				cfg.EPIDs = iniEPIDs
			}
			cfg.Listen, cfg.EPIDs = splitList(cfg.Listen), splitList(cfg.EPIDs)
			if _, ok := os.LookupEnv("KMSD_NDR64"); ok || ndr64Set {
				cfg.ndr64Set = true
			}
			for _, s := range []struct {
				v   string
				dst *time.Duration
			}{{activation, &cfg.ActivationInterval}, {renewal, &cfg.RenewalInterval}} {
				if s.v != "" {
					if err := setSpan(s.dst, s.v); err != nil {
						return err
					}
				}
			}
			return start(ctx, cfg)
		}),
	)
}

// iniPath finds the INI file before the flags are read, because the flags
// and the environment win over it: -i, --ini, or KMSD_INI.
func iniPath(args []string, getenv func(string) string) string {
	path := getenv("KMSD_INI")
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return path
		case (a == "-i" || a == "--ini") && i+1 < len(args):
			path = args[i+1]
			i++
		case strings.HasPrefix(a, "--ini="):
			path = strings.TrimPrefix(a, "--ini=")
		case strings.HasPrefix(a, "-i") && len(a) > 2 && !strings.HasPrefix(a, "--"):
			path = strings.TrimPrefix(a[2:], "=")
		}
	}
	return path
}

// splitList splits each value at its commas, because the environment holds
// a list in one variable.
func splitList(in []string) []string {
	var out []string
	for _, v := range in {
		for p := range strings.SplitSeq(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

// run starts the server and the operations port, and shuts both down when
// ctx ends or SIGTERM or SIGINT arrives (D11).
func run(ctx context.Context, cfg *config) error {
	level := slog.LevelInfo
	if cfg.Verbose {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	srv, m, err := build(cfg, logger)
	if err != nil {
		return err
	}
	listeners, err := listen(ctx, cfg)
	if err != nil {
		return err
	}
	errc := make(chan error, len(listeners)+1)
	for _, l := range listeners {
		logger.Info("listening", "address", l.Addr().String())
		go func() { errc <- srv.Serve(l) }()
	}
	ops := &http.Server{
		Addr:              cfg.OpsListen,
		Handler:           opsHandler(srv.Ready, m),
		ReadHeaderTimeout: 5 * time.Second,
	}
	if cfg.OpsListen != "" {
		var lc net.ListenConfig
		ol, err := lc.Listen(ctx, "tcp", cfg.OpsListen)
		if err != nil {
			return fmt.Errorf("listening on the operations port %s: %w", cfg.OpsListen, err)
		}
		logger.Info("serving the operations port", "address", ol.Addr().String())
		go func() { errc <- ops.Serve(ol) }()
	}
	logger.Info("kmsd started", "version", version)

	var runErr error
	select {
	case <-ctx.Done():
		logger.Info("shutting down", "drain_timeout", cfg.DrainTimeout.String())
	case runErr = <-errc:
		logger.Error("serving", "error", runErr)
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.DrainTimeout)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		logger.Warn("closing the connections that were still open", "error", err)
	}
	_ = ops.Shutdown(sctx)
	if errors.Is(runErr, server.ErrShutdown) || errors.Is(runErr, http.ErrServerClosed) {
		runErr = nil
	}
	return runErr
}

// build makes the server from the settings.
func build(cfg *config, logger *slog.Logger) (*server.Server, *metrics, error) {
	db := kmd.Default()
	if cfg.KMSData != "" {
		b, err := os.ReadFile(cfg.KMSData)
		if err != nil {
			return nil, nil, fmt.Errorf("reading the product database: %w", err)
		}
		if db, err = kmd.Parse(b); err != nil {
			return nil, nil, fmt.Errorf("reading the product database %s: %w", cfg.KMSData, err)
		}
	}
	if err := cfg.check(); err != nil {
		return nil, nil, err
	}
	csvlks := make([]string, len(db.CSVLKs))
	for i, c := range db.CSVLKs {
		csvlks[i] = c.IniName
	}
	p := kmsd.NewPolicy(db)
	p.EPIDs = make([]string, len(db.CSVLKs))
	p.HWIDs = make([]*[8]byte, len(db.CSVLKs))
	for _, s := range cfg.EPIDs {
		e, err := parseEPID(s, csvlks)
		if err != nil {
			return nil, nil, err
		}
		p.EPIDs[e.index], p.HWIDs[e.index] = e.epid, e.hwid
	}
	p.RandomizationLevel = cfg.RandomizationLevel
	p.LCID = uint16(cfg.LCID)
	p.HostBuild = uint16(cfg.HostBuild)
	p.NDR64, p.NDR64Set = cfg.NDR64, cfg.ndr64Set
	p.Whitelisting = uint32(cfg.Whitelisting)
	p.CheckClientTime = cfg.CheckClientTime
	p.ActivationInterval = uint32(cfg.ActivationInterval / time.Minute)
	p.RenewalInterval = uint32(cfg.RenewalInterval / time.Minute)
	m := newMetrics()
	p.Observe = func(e kmsd.Event) { observe(logger, m, db, e) }
	if err := p.Start(); err != nil {
		return nil, nil, fmt.Errorf("starting the policy: %w", err)
	}
	for i, e := range p.EPIDs {
		logger.Info("using a CSVLK", "csvlk", db.CSVLKs[i].IniName, "epid", e, "random", cfg.RandomizationLevel == 1)
	}
	r := &rpc.Server{
		Handler:               p,
		NDR64:                 p.NDR64,
		BTFN:                  cfg.BTFN,
		DisconnectImmediately: cfg.DisconnectImmediately,
		OnBind:                func(s string) { m.binds.inc(s) },
		OnResponse:            func(s uint32) { m.responses.inc(fmt.Sprintf("0x%08X", s)) },
	}
	return &server.Server{
		RPC:           r,
		Timeout:       cfg.Timeout,
		MaxConns:      cfg.MaxWorkers,
		MaxConnsPerIP: cfg.MaxConnsPerIP,
		RejectPublic:  cfg.PublicIPProtection&2 != 0,
		Logger:        logger,
		Metrics:       m.server,
	}, m, nil
}

// check refuses the values that are out of range, as the parsers of vlmcsd
// refuse them.
func (c *config) check() error {
	for _, r := range []struct {
		name      string
		v, lo, hi int
	}{
		{"listen-port", c.Port, 1, 65535},
		{"randomization-level", c.RandomizationLevel, 0, 2},
		{"lcid", c.LCID, 0, 32767},
		{"host-build", c.HostBuild, 0, 65535},
		{"whitelisting-level", c.Whitelisting, 0, 3},
		{"max-workers", c.MaxWorkers, 0, 1<<31 - 1},
		{"max-conns-per-ip", c.MaxConnsPerIP, 0, 1<<31 - 1},
		{"public-ip-protection", c.PublicIPProtection, 0, 3},
	} {
		if r.v < r.lo || r.v > r.hi {
			return fmt.Errorf("checking --%s %d: it must be from %d to %d: %w", r.name, r.v, r.lo, r.hi, ErrSetting)
		}
	}
	if c.PublicIPProtection&1 != 0 {
		return fmt.Errorf("checking --public-ip-protection %d: bit 1 listens on the private addresses of the host only, and a Pod listens on the addresses of its Service: %w", c.PublicIPProtection, ErrDropped)
	}
	if c.Timeout <= 0 || c.DrainTimeout < 0 {
		return fmt.Errorf("checking the timeouts %v and %v: %w", c.Timeout, c.DrainTimeout, ErrSetting)
	}
	return nil
}

// listen opens a listener for each address. An address without a port
// takes the port setting.
func listen(ctx context.Context, cfg *config) ([]net.Listener, error) {
	addrs := cfg.Listen
	if len(addrs) == 0 {
		addrs = []string{""}
	}
	var out []net.Listener
	for _, a := range addrs {
		if _, _, err := net.SplitHostPort(a); err != nil {
			a = net.JoinHostPort(strings.Trim(a, "[]"), strconv.Itoa(cfg.Port))
		}
		l, err := server.Listen(ctx, a)
		if err != nil {
			for _, o := range out {
				_ = o.Close()
			}
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

// observe logs a request and counts it. The product, the version and the
// result have a bound, so they are labels. The CMID, the workstation and the
// address are only in a debug line (D11).
func observe(logger *slog.Logger, m *metrics, db *kmsd.Database, e kmsd.Event) {
	product := db.Name(e.Request.KMSID)
	if product == "" {
		product = "unknown"
	}
	result := "ok"
	if e.Err != nil {
		if h, ok := errors.AsType[kmsd.HRESULT](e.Err); ok {
			result = fmt.Sprintf("0x%08X", uint32(h))
		} else {
			result = "error"
		}
	}
	ver := fmt.Sprintf("%d.%d", e.Request.MajorVer, e.Request.MinorVer)
	m.requests.inc(strconv.Itoa(int(e.Request.MajorVer)), product, result)
	logger.Info("KMS request", "version", ver, "product", product, "result", result)
	args := []any{
		"version", ver, "product", product, "result", result,
		"ip", e.IP, "cmid", e.Request.CMID, "workstation", e.Request.Workstation(),
		"sku", e.Request.ActID, "app", e.Request.AppID,
	}
	if e.Response != nil {
		args = append(args, "epid", e.Response.EPID(), "count", e.Response.Count)
	}
	logger.Debug("KMS request in detail", args...)
}
