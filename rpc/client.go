package rpc

import (
	"encoding/binary"
	"fmt"
	"io"

	"github.com/kenshaw/kmsd"
)

// Client is the RPC side of a KMS client. Its zero value offers neither
// NDR64 nor BTFN. NewClient returns the defaults of vlmcs.
type Client struct {
	// NDR64 offers the NDR64 transfer syntax, UseClientRpcNDR64.
	NDR64 bool
	// BTFN offers bind time feature negotiation, UseClientRpcBTFN.
	BTFN bool
	// Multiplex sets the flag multiplex in the bind, UseMultiplexedRpc.
	Multiplex bool
}

// NewClient returns a client with the defaults of vlmcs: NDR64, BTFN and a
// multiplexed bind.
func NewClient() *Client {
	return &Client{NDR64: true, BTFN: true, Multiplex: true}
}

// Session is one bound connection. It is not safe for use by more than one
// goroutine.
type Session struct {
	rw     io.ReadWriter
	ndr64  bool
	callID uint32
	// firstSent is firstPacketSent in rpc.c. The first request goes with
	// NDR32 even when NDR64 is bound, as vlmcs does.
	firstSent bool
	// HasNDR32, HasNDR64 and HasBTFN tell what the server accepted.
	HasNDR32, HasNDR64, HasBTFN bool
	// Warnings holds what the server did differently from Microsoft RPC.
	// vlmcs prints each of them, and a strict check fails on any.
	Warnings []string
}

// Bind binds a connection, as rpcBindClient does: a bind, and an
// alter-context for NDR32 when the bind did not accept it.
func (c *Client) Bind(rw io.ReadWriter) (*Session, error) {
	s := &Session{rw: rw, ndr64: c.NDR64, callID: firstCallID}
	if err := c.bindOrAlter(s, PTBindReq); err != nil {
		return s, err
	}
	if !s.HasNDR32 {
		return s, c.bindOrAlter(s, PTAlterContextReq)
	}
	return s, nil
}

// bindOrAlter is rpcBindOrAlterClientContext.
func (c *Client) bindOrAlter(s *Session, packetType uint8) error {
	le := binary.LittleEndian
	n := 1
	ctxNDR64, ctxBTFN := -1, -1
	if packetType == PTBindReq {
		if c.NDR64 {
			ctxNDR64 = n
			n++
		}
		if c.BTFN {
			ctxBTFN = n
			n++
		}
	}
	size := HeaderSize + bindRequestSize + (n-1)*ctxItemSize
	req := make([]byte, size)
	h := newHeader(packetType, uint16(size), s.callID)
	if c.Multiplex {
		h.packetFlags |= PFMultiplex
	}
	h.put(req)
	body := req[HeaderSize:]
	le.PutUint16(body[0:], maxFrag)
	le.PutUint16(body[2:], maxFrag)
	le.PutUint32(body[8:], uint32(n))
	for i := range n {
		it := body[12+i*ctxItemSize:]
		le.PutUint16(it[0:], uint16(i))
		le.PutUint16(it[2:], 1)
		copy(it[4:20], interfaceUUID[:])
		le.PutUint16(it[20:], 1)
		syntax, version := transferSyntaxNDR32, uint32(2)
		switch i {
		case ctxNDR64:
			syntax, version = transferSyntaxNDR64, 1
		case ctxBTFN:
			syntax, version = btfn, 1
		}
		copy(it[24:40], syntax[:])
		le.PutUint32(it[40:], version)
	}
	if _, err := s.rw.Write(req); err != nil {
		return fmt.Errorf("sending the bind: %w", err)
	}

	want := uint8(PTBindAck)
	if packetType == PTAlterContextReq {
		want = PTAlterContextResp
	}
	rh, err := readHeader(s.rw)
	if err != nil {
		return fmt.Errorf("reading the bind ack: %w", err)
	}
	if err := s.checkResponseHeader(rh, h, want); err != nil {
		return err
	}
	if rh.fragLength < HeaderSize {
		return ErrProtocolError
	}
	resp := make([]byte, int(rh.fragLength)-HeaderSize)
	if _, err := io.ReadFull(s.rw, resp); err != nil {
		return fmt.Errorf("reading the bind ack: %w", err)
	}
	shift := 0
	if len(resp) >= 10 && le.Uint16(resp[8:]) < 3 {
		shift = 4
	}
	if len(resp) < bindResponseSize-shift {
		return ErrProtocolError
	}
	var status error
	if got := le.Uint32(resp[16-shift:]); got != uint32(n) {
		s.warnf("Fatal: Expected %d CTX items but got %d", n, got)
		status = ErrProtocolError
	}
	results := resp[bindResponseSize-shift:]
	for i := range n {
		name := "NDR32"
		switch i {
		case ctxBTFN:
			name = "BTFN"
		case ctxNDR64:
			name = "NDR64"
		}
		if len(results) < (i+1)*ctxResultSize {
			return ErrProtocolError
		}
		res := results[i*ctxResultSize:]
		ackResult, ackReason := le.Uint16(res[0:]), le.Uint16(res[2:])
		version := le.Uint32(res[20:])
		if ackResult == bindNack {
			if [16]byte(res[4:20]) != ([16]byte{}) {
				s.warnf("Warning: Rejected transfer syntax %s did not return NULL Guid", name)
			}
			if version != 0 {
				s.warnf("Warning: Rejected transfer syntax %s did not return syntax version 0 but %d", name, version)
			}
			if ackReason == abstractSyntaxUnsupported {
				s.warnf("Warning: Transfer syntax %s does not support KMS activation", name)
			} else if ackReason != syntaxUnsupported {
				s.warnf("Warning: Rejected transfer syntax %s did not return ack reason RPC_SYNTAX_UNSUPPORTED", name)
			}
			continue
		}
		if i == ctxBTFN {
			if ackResult != bindAck {
				s.warnf("Warning: BTFN did not respond with RPC_BIND_ACK or RPC_BIND_NACK")
			}
			if ackReason != btfnSecContextMultiplex|btfnKeepOrphan {
				s.warnf("Warning: BTFN did not return expected feature mask 0x3 but 0x%X", ackReason)
			}
			s.HasBTFN = true
			continue
		}
		item := body[12+i*ctxItemSize:]
		ok := true
		if ackResult != bindAccept {
			s.warnf("Fatal: transfer syntax %s returned an invalid status, neither RPC_BIND_ACCEPT nor RPC_BIND_NACK", name)
			status, ok = ErrProtocolError, false
		}
		if [16]byte(res[4:20]) != [16]byte(item[24:40]) {
			s.warnf("Fatal: Transfer syntax of RPC bind request and response does not match")
			status, ok = ErrUnsupportedSyn, false
		}
		if version != le.Uint32(item[40:]) {
			s.warnf("Fatal: Expected transfer syntax version %d for %s but got %d", le.Uint32(item[40:]), name, version)
			status, ok = ErrUnsupportedSyn, false
		}
		if ackReason != 0 {
			s.warnf("Warning: Ack reason should be 0 but is %d", ackReason)
		}
		// The C client sets a flag only while no context failed so far.
		if ok && status == nil {
			if i == ctxNDR64 {
				s.HasNDR64 = true
			}
			if i == 0 {
				s.HasNDR32 = true
			}
		}
	}
	if !s.HasNDR64 && !s.HasNDR32 {
		s.warnf("Fatal: Could neither negotiate NDR32 nor NDR64 with the RPC server")
		return ErrNoProtocolSeqs
	}
	return status
}

// Send sends one KMS request and returns the KMS response, as
// rpcSendRequest does. A status that the server returns in place of a
// response is a kmsd.HRESULT error.
func (s *Session) Send(kmsRequest []byte) ([]byte, error) {
	le := binary.LittleEndian
	useNDR64 := s.HasNDR64 && s.ndr64 && s.firstSent
	defer func() { s.firstSent = true }()
	head := requestSize
	if useNDR64 {
		head = request64Size
	}
	size := HeaderSize + head + len(kmsRequest)
	req := make([]byte, size)
	h := newHeader(PTRequest, uint16(size), s.callID)
	s.callID++
	h.put(req)
	body := req[HeaderSize:]
	if useNDR64 {
		le.PutUint32(body[0:], uint32(len(kmsRequest)+16))
		le.PutUint16(body[4:], 1)
		le.PutUint64(body[8:], uint64(len(kmsRequest)))
		le.PutUint64(body[16:], uint64(len(kmsRequest)))
	} else {
		le.PutUint32(body[0:], uint32(len(kmsRequest)+8))
		le.PutUint32(body[8:], uint32(len(kmsRequest)))
		le.PutUint32(body[12:], uint32(len(kmsRequest)))
	}
	copy(body[head:], kmsRequest)
	if _, err := s.rw.Write(req); err != nil {
		return nil, fmt.Errorf("sending the request: %w", err)
	}

	rh, err := readHeader(s.rw)
	if err != nil {
		return nil, fmt.Errorf("reading the response: %w", err)
	}
	if err := s.checkResponseHeader(rh, h, PTResponse); err != nil {
		return nil, err
	}
	if rh.fragLength < HeaderSize {
		return nil, ErrProtocolError
	}
	resp := make([]byte, int(rh.fragLength)-HeaderSize)
	if _, err := io.ReadFull(s.rw, resp); err != nil {
		return nil, fmt.Errorf("reading the response: %w", err)
	}
	stub := 12
	if useNDR64 {
		stub = 24
	}
	if len(resp) < 8+stub {
		return nil, ErrProtocolError
	}
	if resp[6] != 0 {
		return nil, ErrCallCancelled
	}
	wantCtx := uint16(0)
	if useNDR64 {
		wantCtx = 1
	}
	if le.Uint16(resp[4:]) != wantCtx {
		return nil, ErrContextDamaged
	}
	var n, n2, maxSize uint64
	if useNDR64 {
		n, maxSize, n2 = le.Uint64(resp[8:]), le.Uint64(resp[16:]), le.Uint64(resp[24:])
	} else {
		n, maxSize, n2 = uint64(le.Uint32(resp[8:])), uint64(le.Uint32(resp[12:])), uint64(le.Uint32(resp[16:]))
	}
	if maxSize == 0 {
		// The status sits where the size of the data sits otherwise.
		return nil, statusError(uint32(n2))
	}
	if n != n2 {
		s.warnf("Fatal: NDR data length (%d) does not match NDR data size (%d)", n, n2)
		return nil, ErrProtocolError
	}
	data := resp[8+stub:]
	if uint64(len(data)) < n+4 {
		return nil, ErrProtocolError
	}
	l := int(n) + stub + 4
	pad := ((^l & 3) + 1) & 3
	if l+pad != int(le.Uint32(resp[0:])) {
		s.warnf("Warning: RPC stub size is %d, should be %d (probably incorrect padding)", le.Uint32(resp[0:]), l+pad)
	} else {
		for _, b := range data[min(int(n)+4, len(data)):min(int(n)+4+pad, len(data))] {
			if b != 0 {
				s.warnf("Warning: RPC stub data not padded to zeros according to Microsoft standard")
				break
			}
		}
	}
	// The return code follows the data, where rpcRequest writes it.
	if status := le.Uint32(data[n:]); status != 0 {
		return nil, statusError(status)
	}
	return data[:n], nil
}

// statusError returns the error for a status that the server sent: an
// HRESULT when its top bit is set, and an RPC status otherwise.
func statusError(status uint32) error {
	if status&0x80000000 != 0 {
		return kmsd.HRESULT(status)
	}
	return StatusError(status)
}

func (s *Session) warnf(format string, args ...any) {
	s.Warnings = append(s.Warnings, fmt.Sprintf(format, args...))
}

// checkResponseHeader is checkRpcResponseHeader, with checkRpcHeader.
func (s *Session) checkResponseHeader(rh, req header, want uint8) error {
	var status error
	if rh.packetType != want {
		s.warnf("Fatal: Received wrong RPC packet type. Expected %d but got %d", want, rh.packetType)
		status = ErrProtocolError
	}
	if rh.dataRepresentation != dataRepresentation {
		s.warnf("Fatal: RPC response does not conform to Microsoft's limited support of DCE RPC")
		status = ErrProtocolError
	}
	if rh.authLength != 0 {
		s.warnf("Fatal: RPC response requests authentication")
		status = ErrUnknownAuthn
	}
	if rh.packetFlags&(PFFirst|PFLast) != PFFirst|PFLast {
		s.warnf("Fatal: RPC packet flags RPC_PF_FIRST and RPC_PF_LAST are not both set.")
		status = ErrCannotSupport
	}
	for _, f := range []struct {
		flag uint8
		name string
	}{
		{PFCancelPending, "RPC_PF_CANCEL_PENDING"},
		{PFReserved, "RPC_PF_RESERVED"},
		{PFNotExec, "RPC_PF_NOT_EXEC"},
		{PFMaybe, "RPC_PF_MAYBE"},
		{PFObject, "RPC_PF_OBJECT"},
	} {
		if rh.packetFlags&f.flag != 0 {
			s.warnf("Warning: %s should not be set", f.name)
		}
	}
	if rh.versionMajor != 5 || rh.versionMinor != 0 {
		s.warnf("Fatal: Expected RPC version 5.0 and got %d.%d", rh.versionMajor, rh.versionMinor)
		status = ErrInvalidVersion
	}
	if want == PTBindAck {
		if rh.packetFlags&PFMultiplex != req.packetFlags&PFMultiplex {
			s.warnf("Warning: RPC_PF_MULTIPLEX of RPC request and response should match")
		}
	} else if rh.packetFlags&PFMultiplex != 0 {
		s.warnf("Warning: RPC_PF_MULTIPLEX should not be set")
	}
	if status == nil && rh.callID == 1 {
		s.warnf("Warning: Buggy RPC of Wine detected. Call Id of Response is always 1")
	} else if rh.callID != req.callID {
		s.warnf("Fatal: Sent Call Id %d but received answer for Call Id %d", req.callID, rh.callID)
		status = ErrProtocolError
	}
	return status
}
