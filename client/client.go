// Package client is a KMS client that sends activation requests and checks
// the responses. It ports vlmcs.c and the client half of network.c of vlmcsd
// at the reference commit (D1). It finds a server by the DNS SRV record
// _vlmcs._tcp with net.Resolver, which replaces dns_srv.c (D8).
package client

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/kenshaw/kmsd"
	"github.com/kenshaw/kmsd/rpc"
)

// DefaultTimeout is the time that a dial, a read or a write can wait.
const DefaultTimeout = 30 * time.Second

// DefaultPort is the TCP port of KMS.
const DefaultPort = 1688

// Client dials KMS servers. Set its fields before the first Dial.
type Client struct {
	// RPC binds each connection. nil means rpc.NewClient().
	RPC *rpc.Client
	// Timeout is the time that a dial, a read or a write can wait. 0 means
	// DefaultTimeout.
	Timeout time.Duration
	// Resolver finds a server by its SRV record. nil means
	// net.DefaultResolver.
	Resolver *net.Resolver
	// Now is the clock. nil means time.Now (D14).
	Now func() time.Time
	// Rand is the source of randomness. nil means crypto/rand (D14).
	Rand io.Reader
}

// Error is an error of this package.
type Error string

// Error satisfies the error interface.
func (err Error) Error() string { return string(err) }

// Errors.
const (
	// ErrNoServer is the error when no server of an SRV record answers.
	ErrNoServer Error = "no KMS server answered"
	// ErrProduct is the error for a product that the database does not hold.
	ErrProduct Error = "the product is not in the database"
)

// Conn is a bound connection to a server.
type Conn struct {
	conn    net.Conn
	session *rpc.Session
	c       *Client
	// Addr is the address of the server.
	Addr string
}

// Dial connects to a server and binds the connection. addr is a host with
// an optional port, or a domain that starts with a period, which Dial looks
// up as the SRV record _vlmcs._tcp of the domain, as vlmcs does.
func (c *Client) Dial(ctx context.Context, addr string) (*Conn, error) {
	var addrs []string
	if domain, ok := strings.CutPrefix(addr, "."); ok {
		r := c.Resolver
		if r == nil {
			r = net.DefaultResolver
		}
		_, srvs, err := r.LookupSRV(ctx, "vlmcs", "tcp", domain)
		if err != nil {
			return nil, fmt.Errorf("looking up the SRV record of %s: %w", domain, err)
		}
		for _, s := range srvs {
			addrs = append(addrs, net.JoinHostPort(strings.TrimSuffix(s.Target, "."), strconv.Itoa(int(s.Port))))
		}
	} else {
		if _, _, err := net.SplitHostPort(addr); err != nil {
			addr = net.JoinHostPort(strings.Trim(addr, "[]"), strconv.Itoa(DefaultPort))
		}
		addrs = []string{addr}
	}
	var last error = ErrNoServer
	for _, a := range addrs {
		conn, err := c.dial(ctx, a)
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, last
}

func (c *Client) dial(ctx context.Context, addr string) (*Conn, error) {
	d := net.Dialer{Timeout: c.timeout()}
	nc, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("connecting to %s: %w", addr, err)
	}
	r := c.RPC
	if r == nil {
		r = rpc.NewClient()
	}
	conn := &Conn{conn: nc, c: c, Addr: addr}
	s, err := r.Bind(&deadlineConn{Conn: nc, timeout: c.timeout()})
	conn.session = s
	if err != nil {
		_ = nc.Close()
		return conn, fmt.Errorf("binding to %s: %w", addr, err)
	}
	return conn, nil
}

// Session returns the RPC session, which tells what the server accepted
// and how it differed from Microsoft RPC.
func (cn *Conn) Session() *rpc.Session { return cn.session }

// Close closes the connection.
func (cn *Conn) Close() error { return cn.conn.Close() }

// Reply is the answer to one activation request.
type Reply struct {
	// Response is the base response.
	Response *kmsd.Response
	// HWID is the HWID of a V6 response, and zero otherwise.
	HWID [8]byte
	// Result holds the checks of the client.
	Result kmsd.Result
	// Size is the size of the response as it arrived.
	Size int
}

// Activate sends one request for base and checks the response, as
// SendActivationRequest in vlmcs.c does. It reads the response by the
// version that the response names. A status that the server sends in place
// of a response is a kmsd.HRESULT error.
func (cn *Conn) Activate(base *kmsd.Request) (*Reply, error) {
	var req []byte
	if base.MajorVer < 5 {
		req = kmsd.NewRequestV4(base)
	} else {
		var err error
		if req, err = kmsd.NewRequestV6(base, cn.c.random()); err != nil {
			return nil, err
		}
	}
	resp, err := cn.session.Send(req)
	if err != nil {
		return nil, err
	}
	if len(resp) < 4 {
		return nil, fmt.Errorf("reading a response of %d bytes: %w", len(resp), kmsd.ErrShort)
	}
	reply := &Reply{Size: len(resp)}
	if binary.LittleEndian.Uint16(resp[2:]) == 4 {
		reply.Response, reply.Result, err = kmsd.DecryptResponseV4(resp, req)
	} else {
		reply.Response, reply.HWID, reply.Result, err = kmsd.DecryptResponseV6(resp, req)
	}
	return reply, err
}

func (c *Client) timeout() time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	return DefaultTimeout
}

func (c *Client) random() io.Reader {
	if c.Rand != nil {
		return c.Rand
	}
	return defaultRand
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return defaultNow()
}

// deadlineConn sets the deadline before each read and each write.
type deadlineConn struct {
	net.Conn

	timeout time.Duration
}

func (c *deadlineConn) Read(p []byte) (int, error) {
	if err := c.SetReadDeadline(deadline(c.timeout)); err != nil {
		return 0, err
	}
	return c.Conn.Read(p)
}

func (c *deadlineConn) Write(p []byte) (int, error) {
	if err := c.SetWriteDeadline(deadline(c.timeout)); err != nil {
		return 0, err
	}
	return c.Conn.Write(p)
}
