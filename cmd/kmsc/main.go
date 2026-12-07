// Command kmsc is a KMS client that tests a KMS server. It sends activation
// requests and checks each response as strictly as vlmcs does. It is vlmcs
// of the reference commit, ported to Go (D1, D5).
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/xo/ox"

	"github.com/kenshaw/kmsd"
	"github.com/kenshaw/kmsd/client"
	"github.com/kenshaw/kmsd/kmd"
	"github.com/kenshaw/kmsd/rpc"
)

// version is set by the build, with -ldflags "-X main.version=v1.0.0".
var version = "0.0.0-dev"

// Error is an error of the command.
type Error string

// Error satisfies the error interface.
func (err Error) Error() string { return string(err) }

// Errors.
const (
	// ErrFailed is the error when a response fails a check.
	ErrFailed Error = "a response failed a check"
	// ErrSetting is the error for a flag that is out of range.
	ErrSetting Error = "the setting is out of range"
)

// options are the flags of kmsc, which are the flags of vlmcs.
type options struct {
	v4, v5, v6     bool
	product        string
	list           bool
	requests       int
	ndr64, btfn    bool
	noMultiplex    bool
	cmid, prevCMID string
	workstation    string
	required       int
	vm             bool
	licenseStatus  int
	expiration     int
	app, sku, kms  string
	protocol       string
	reconnect      bool
	kmsData        string
	verbose        bool
}

func main() {
	if err := runMain(context.Background(), os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "kmsc:", err)
		os.Exit(1)
	}
}

func runMain(ctx context.Context, args []string, out io.Writer) error {
	o := &options{product: "Windows 10 Enterprise", ndr64: true, btfn: true, licenseStatus: -1, expiration: -1, required: -1}
	return ox.RunError(ctx,
		ox.Usage("kmsc", "a KMS client that tests a KMS server"),
		ox.VersionString(version),
		ox.Defaults(),
		ox.Args(args...),
		ox.Pipe(os.Stdin, out, os.Stderr),
		ox.Flags().
			Bool("v4", "send V4 requests", ox.Short("4"), ox.Bind(&o.v4)).
			Bool("v5", "send V5 requests", ox.Short("5"), ox.Bind(&o.v5)).
			Bool("v6", "send V6 requests", ox.Short("6"), ox.Bind(&o.v6)).
			String("product", "the product, by name or by number (default: Windows 10 Enterprise)", ox.Short("l"), ox.Bind(&o.product)).
			Bool("list", "list the products, then exit", ox.Short("x"), ox.Bind(&o.list)).
			Int("requests", "the count of requests (default: enough to charge the server)", ox.Short("n"), ox.Bind(&o.requests)).
			Bool("ndr64", "offer the NDR64 transfer syntax (default: true)", ox.Short("N"), ox.Bind(&o.ndr64)).
			Bool("btfn", "offer bind time feature negotiation (default: true)", ox.Short("B"), ox.Bind(&o.btfn)).
			Bool("no-multiplex", "send a bind without the flag multiplex", ox.Short("p"), ox.Bind(&o.noMultiplex)).
			String("cmid", "the client machine ID (default: random)", ox.Short("c"), ox.Bind(&o.cmid)).
			String("previous-cmid", "the previous client machine ID", ox.Short("o"), ox.Bind(&o.prevCMID)).
			String("workstation", "the workstation name (default: random)", ox.Short("w"), ox.Bind(&o.workstation)).
			Int("required-clients", "the count of clients that the product needs", ox.Short("r"), ox.Bind(&o.required)).
			Bool("vm", "claim to be a virtual machine", ox.Short("m"), ox.Bind(&o.vm)).
			Int("license-status", "the license status, from 0 to 6 (default: 2)", ox.Short("t"), ox.Bind(&o.licenseStatus)).
			Int("binding-expiration", "the time in minutes until the status expires (default: 43200)", ox.Short("g"), ox.Bind(&o.expiration)).
			String("app-id", "a custom application ID", ox.Short("a"), ox.Bind(&o.app)).
			String("sku-id", "a custom activation ID", ox.Short("s"), ox.Bind(&o.sku)).
			String("kms-id", "a custom KMS ID", ox.Short("k"), ox.Bind(&o.kms)).
			String("protocol", "a protocol version, such as 6.0, which can be one that is not valid", ox.Short("K"), ox.Bind(&o.protocol)).
			Bool("reconnect", "use a new connection for each request", ox.Short("T"), ox.Bind(&o.reconnect)).
			String("kms-data", "a product database that replaces the embedded one", ox.Short("j"), ox.Bind(&o.kmsData)).
			Bool("verbose", "print each request and response in full", ox.Bind(&o.verbose)),
		ox.ValidArgs(0, 1),
		ox.Exec(func(ctx context.Context, args []string) error {
			addr := "127.0.0.1"
			if len(args) > 0 {
				addr = args[0]
			}
			return run(ctx, o, addr, out)
		}),
	)
}

func run(ctx context.Context, o *options, addr string, out io.Writer) error {
	db := kmd.Default()
	if o.kmsData != "" {
		b, err := os.ReadFile(o.kmsData)
		if err != nil {
			return fmt.Errorf("reading the product database: %w", err)
		}
		if db, err = kmd.Parse(b); err != nil {
			return fmt.Errorf("reading the product database %s: %w", o.kmsData, err)
		}
	}
	if o.list {
		for i, p := range db.SKUs {
			fmt.Fprintf(out, "%3d = %s\n", i+1, p.Name)
		}
		return nil
	}
	sku, err := client.FindSKU(db, o.product)
	if err != nil {
		return err
	}
	c := &client.Client{RPC: &rpc.Client{NDR64: o.ndr64, BTFN: o.btfn, Multiplex: !o.noMultiplex}}
	base, err := c.NewRequest(db, sku)
	if err != nil {
		return err
	}
	n := o.requests
	if n <= 0 {
		// vlmcs sends enough requests to charge the server: one less than
		// the count that the product needs.
		n = max(int(base.NPolicy)-1, 1)
	}

	var conn *client.Conn
	defer func() {
		if conn != nil {
			_ = conn.Close()
		}
	}()
	failed := false
	for i := range n {
		if conn == nil || o.reconnect {
			if conn != nil {
				_ = conn.Close()
			}
			fmt.Fprintf(out, "Connecting to %s ... ", addr)
			if conn, err = c.Dial(ctx, addr); err != nil {
				fmt.Fprintln(out, "failed")
				if conn != nil {
					printWarnings(out, conn.Session())
				}
				return err
			}
			fmt.Fprintln(out, "successful")
			printWarnings(out, conn.Session())
		}
		req, err := c.NewRequest(db, sku)
		if err != nil {
			return err
		}
		if err := o.apply(req); err != nil {
			return err
		}
		fmt.Fprintf(out, "Sending activation request (KMS V%d) %d of %d ", req.MajorVer, i+1, n)
		reply, err := conn.Activate(req)
		printWarnings(out, conn.Session())
		if err != nil {
			if h, ok := errors.AsType[kmsd.HRESULT](err); ok {
				fmt.Fprintf(out, "\nError 0x%08X while sending request %d of %d\n", uint32(h), i+1, n)
			}
			return err
		}
		fmt.Fprintf(out, " -> %s", reply.Response.EPID())
		if req.MajorVer > 5 {
			fmt.Fprintf(out, " (%016X)", reply.HWID)
		}
		fmt.Fprintln(out)
		if !checkReply(out, reply) {
			failed = true
		}
		if o.verbose {
			printReply(out, db, req, reply)
		}
	}
	if failed {
		return ErrFailed
	}
	return nil
}

// apply sets the flags that change a request.
func (o *options) apply(r *kmsd.Request) error {
	switch {
	case o.v4:
		r.MajorVer = 4
	case o.v5:
		r.MajorVer = 5
	case o.v6:
		r.MajorVer = 6
	}
	if o.protocol != "" {
		major, minor, _ := strings.Cut(o.protocol, ".")
		ma, err1 := strconv.ParseUint(major, 10, 16)
		mi, err2 := strconv.ParseUint(minor, 10, 16)
		if err1 != nil || (minor != "" && err2 != nil) {
			return fmt.Errorf("reading the protocol %q: %w", o.protocol, ErrSetting)
		}
		r.MajorVer, r.MinorVer = uint16(ma), uint16(mi)
	}
	for _, g := range []struct {
		s   string
		dst *kmsd.GUID
	}{{o.cmid, &r.CMID}, {o.prevCMID, &r.CMIDPrev}, {o.app, &r.AppID}, {o.sku, &r.ActID}, {o.kms, &r.KMSID}} {
		if g.s == "" {
			continue
		}
		v, err := kmsd.ParseGUID(g.s)
		if err != nil {
			return err
		}
		*g.dst = v
	}
	if o.workstation != "" {
		r.SetWorkstation(o.workstation)
	}
	if o.required >= 0 {
		r.NPolicy = uint32(o.required)
	}
	if o.vm {
		r.VMInfo = 1
	}
	if o.licenseStatus >= 0 {
		if o.licenseStatus > 6 {
			return fmt.Errorf("reading the license status %d: %w", o.licenseStatus, ErrSetting)
		}
		r.LicenseStatus = uint32(o.licenseStatus)
	}
	if o.expiration >= 0 {
		r.BindingExpiration = uint32(o.expiration)
	}
	return nil
}

func printWarnings(out io.Writer, s *rpc.Session) {
	if s == nil {
		return
	}
	for _, w := range s.Warnings {
		fmt.Fprintf(out, "\n%s\n", w)
	}
	s.Warnings = nil
}

// checkReply prints a warning for each check that a response fails, in the
// words of displayResponse in vlmcs.c, and reports whether all passed.
func checkReply(out io.Writer, r *client.Reply) bool {
	res := r.Result
	checks := []struct {
		ok   bool
		text string
	}{
		{res.DecryptSuccess, "Response could not be decrypted"},
		{res.VersionOK, "Protocol version of response does not match request"},
		{res.PIDLengthOK, "ePID length is invalid"},
		{res.HashOK, "Hash of response is invalid"},
		{res.TimeStampOK, "Time stamp of response does not match request"},
		{res.ClientMachineIDOK, "Client machine ID of response does not match request"},
		{res.IVsOK, "IVs of response do not match request"},
		{res.HMACOK, "HMAC of response is invalid"},
		{res.IVNotSuspicious, "The IVs of request and response are identical, which is what a KMS emulator does"},
		{res.EffectiveResponseSize == res.CorrectResponseSize, fmt.Sprintf("The response is %d bytes, and should be %d", res.EffectiveResponseSize, res.CorrectResponseSize)},
	}
	ok := true
	for _, c := range checks {
		if !c.ok {
			fmt.Fprintf(out, "WARNING: %s\n", c.text)
			ok = false
		}
	}
	return ok
}

func printReply(out io.Writer, db *kmsd.Database, req *kmsd.Request, r *client.Reply) {
	resp := r.Response
	fmt.Fprintf(out, "\nRequest Parameters\n==================\n\n")
	fmt.Fprintf(out, "Protocol version                : %d.%d\n", req.MajorVer, req.MinorVer)
	fmt.Fprintf(out, "Application ID                  : %v (%s)\n", req.AppID, db.Name(req.AppID))
	fmt.Fprintf(out, "SKU ID (aka Activation ID)      : %v (%s)\n", req.ActID, db.Name(req.ActID))
	fmt.Fprintf(out, "KMS ID (aka KMS counted ID)     : %v (%s)\n", req.KMSID, db.Name(req.KMSID))
	fmt.Fprintf(out, "Client machine ID               : %v\n", req.CMID)
	fmt.Fprintf(out, "Workstation name                : %s\n", req.Workstation())
	fmt.Fprintf(out, "N count policy (minimum clients): %d\n", req.NPolicy)
	fmt.Fprintf(out, "\nResponse from KMS server\n========================\n\n")
	fmt.Fprintf(out, "Size of KMS Response            : %d (0x%x)\n", r.Size, r.Size)
	fmt.Fprintf(out, "Protocol version                : %d.%d\n", resp.MajorVer, resp.MinorVer)
	fmt.Fprintf(out, "KMS host extended PID           : %s\n", resp.EPID())
	if resp.MajorVer > 5 {
		fmt.Fprintf(out, "KMS host Hardware ID            : %016X\n", r.HWID)
	}
	fmt.Fprintf(out, "Client machine ID               : %v\n", resp.CMID)
	fmt.Fprintf(out, "KMS host current active clients : %d\n", resp.Count)
	fmt.Fprintf(out, "Renewal interval policy         : %d\n", resp.RenewalInterval)
	fmt.Fprintf(out, "Activation interval policy      : %d\n\n", resp.ActivationInterval)
}
