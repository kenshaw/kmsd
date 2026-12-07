package rpc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"

	"github.com/kenshaw/kmsd"
)

// Handler answers one KMS request, from its version on. A kmsd.HRESULT
// error is the code that the server sends in place of a response. Any other
// error sends 0x8007000D. *kmsd.Policy is a Handler.
type Handler interface {
	Respond(req []byte, ip string) ([]byte, error)
}

// Server is the RPC side of a KMS server. It holds the settings of vlmcsd
// that change the RPC answers. It holds no state that changes, so more than
// one goroutine can use it.
type Server struct {
	// Handler answers the KMS requests.
	Handler Handler
	// NDR64 accepts the NDR64 transfer syntax, UseServerRpcNDR64.
	NDR64 bool
	// BTFN answers bind time feature negotiation, UseServerRpcBTFN.
	BTFN bool
	// DisconnectImmediately closes the connection after the first response,
	// DisconnectImmediately in shared_globals.c.
	DisconnectImmediately bool
	// OnBind, when set, is called for each context that a bind or an
	// alter-context accepts, with "ndr32", "ndr64" or "btfn" (D11).
	OnBind func(syntax string)
	// OnResponse, when set, is called for each response to a request, with
	// the status that ends it: 0, or the code of the refusal (D11).
	OnResponse func(status uint32)
}

// Conn describes one connection to the server.
type Conn struct {
	// AssocGroup is the association group that the bind ack names. vlmcsd
	// starts from a random number and adds 1 for each connection.
	AssocGroup uint32
	// Port is the local port of the connection in decimal, which the bind
	// ack names as its secondary address.
	Port string
	// IP is the address of the client, for the log.
	IP string
}

// ErrClosed is returned by Serve when it closes the connection because of
// what the client sent: a PDU of a type that the server does not answer, a
// PDU that is too long, or a bind that is too short.
const ErrClosed Error = "the server closed the connection because of the client"

// Error is an error of this package.
type Error string

// Error satisfies the error interface.
func (err Error) Error() string { return string(err) }

// state is the state of one connection: the contexts that the client bound,
// NdrCtx and Ndr64Ctx in rpcServer.
type state struct {
	ndrCtx, ndr64Ctx uint16
}

// Serve answers the PDUs of one connection until the client closes it, as
// rpcServer does. It returns nil when the client closes the connection at
// the end of a PDU, ErrClosed when the server closes it because of the
// client, and the error of rw otherwise. The caller sets the deadlines on rw
// and closes it.
func (s *Server) Serve(rw io.ReadWriter, c Conn) error {
	st := state{ndrCtx: invalidContext, ndr64Ctx: invalidContext}
	for {
		h, err := readHeader(rw)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		resp, done, err := s.answer(&st, h, rw, c)
		if err != nil || resp == nil {
			return err
		}
		if _, err := rw.Write(resp); err != nil {
			return err
		}
		if done {
			return nil
		}
	}
}

// answer reads the body of one PDU and returns the PDU that answers it, and
// whether the connection closes after it.
func (s *Server) answer(st *state, h header, r io.Reader, c Conn) ([]byte, bool, error) {
	switch h.packetType {
	case PTBindReq, PTRequest, PTAlterContextReq:
	default:
		return nil, false, ErrClosed
	}
	// The length counts the header. A length shorter than the header wraps
	// to a large number in the C code, which then closes the connection.
	if h.fragLength < HeaderSize || int(h.fragLength)-HeaderSize > MaxRequestBody {
		return nil, false, ErrClosed
	}
	body := make([]byte, int(h.fragLength)-HeaderSize)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, false, err
	}
	var out []byte
	if h.packetType == PTRequest {
		valid := checkRequestSize(st, body)
		out = s.request(st, body, valid, c.IP)
	} else {
		if !checkBindSize(body) {
			return nil, false, ErrClosed
		}
		out = s.bind(st, body, h.packetType, c)
	}

	resp := make([]byte, HeaderSize, HeaderSize+len(out))
	rh := h
	if len(out) == faultSize {
		// The server writes a fault with its own call ID, which stays at
		// firstCallID because only the client counts it up.
		rh = newHeader(PTFault, faultSize, firstCallID)
		rh.packetFlags = PFFirst | PFLast | PFNotExec
		out = out[:faultSize-HeaderSize]
	} else {
		rh.fragLength = uint16(HeaderSize + len(out))
		switch h.packetType {
		case PTBindReq:
			rh.packetType = PTBindAck
		case PTRequest:
			rh.packetType = PTResponse
		case PTAlterContextReq:
			rh.packetType = PTAlterContextResp
			rh.packetFlags = PFFirst | PFLast
		}
	}
	rh.put(resp)
	resp = append(resp, out...)
	done := s.DisconnectImmediately && (rh.packetType == PTResponse || rh.packetType == PTFault)
	return resp, done, nil
}

// checkBindSize is checkRpcBindSize: the bind holds as many contexts as it
// says. The count is a 32 bit number, so this checks it in 64 bits, where
// the C code can wrap.
func checkBindSize(body []byte) bool {
	if len(body) < bindRequestSize {
		return false
	}
	n := uint64(binary.LittleEndian.Uint32(body[8:]))
	return uint64(len(body)) >= bindRequestSize-ctxItemSize+n*ctxItemSize
}

// bind is rpcBind, for a bind and an alter-context.
func (s *Server) bind(st *state, body []byte, packetType uint8, c Conn) []byte {
	le := binary.LittleEndian
	n := int(le.Uint32(body[8:]))
	items := body[12:]
	item := func(i int) []byte { return items[i*ctxItemSize : (i+1)*ctxItemSize] }

	// The secondary address is the local port as text with its zero. An
	// alter-context has none, and then the results move 4 bytes up.
	port := []byte(nil)
	if packetType != PTAlterContextReq && c.Port != "" && len(c.Port) < 6 {
		port = append([]byte(c.Port), 0)
	}
	shift := 0
	if len(port) < 3 {
		shift = 4
	}
	out := make([]byte, bindResponseSize+n*ctxResultSize-shift)
	copy(out[0:4], body[0:4])
	le.PutUint32(out[4:], c.AssocGroup)
	le.PutUint16(out[8:], uint16(len(port)))
	copy(out[10:], port)
	le.PutUint32(out[16-shift:], uint32(n))
	results := out[bindResponseSize-shift:]

	ndr64Possible := false
	for i := range n {
		it := item(i)
		syntax := [16]byte(it[24:40])
		if syntax == transferSyntaxNDR32 {
			st.ndrCtx = le.Uint16(it[0:])
		}
		if s.NDR64 && syntax == transferSyntaxNDR64 {
			ndr64Possible = true
			st.ndr64Ctx = le.Uint16(it[0:])
		}
	}

	for i := range n {
		it := item(i)
		syntax := it[24:40]
		res := results[i*ctxResultSize : (i+1)*ctxResultSize]
		nack := uint16(abstractSyntaxUnsupported)
		isInterface := [16]byte(it[4:20]) == interfaceUUID
		if isInterface {
			nack = syntaxUnsupported
		}
		accept := func(ts [16]byte, version uint32) {
			le.PutUint16(res[0:], bindAccept)
			le.PutUint16(res[2:], bindAccept)
			copy(res[4:20], ts[:])
			le.PutUint32(res[20:], version)
		}
		if isInterface && !ndr64Possible && [16]byte(syntax) == transferSyntaxNDR32 {
			accept(transferSyntaxNDR32, 2)
			s.onBind("ndr32")
			continue
		}
		if [16]byte(syntax) == transferSyntaxNDR64 {
			if !s.NDR64 {
				nack = syntaxUnsupported
			}
			if isInterface && ndr64Possible {
				accept(transferSyntaxNDR64, 1)
				s.onBind("ndr64")
				continue
			}
		}
		if bytes.Equal(syntax[:8], btfn[:8]) {
			nack = syntaxUnsupported
			if s.BTFN {
				le.PutUint16(res[0:], bindAck)
				// The GUID holds the features that the client asks for.
				le.PutUint16(res[2:], le.Uint16(syntax[8:])&(btfnSecContextMultiplex|btfnKeepOrphan))
				s.onBind("btfn")
				continue
			}
		}
		le.PutUint16(res[0:], bindNack)
		le.PutUint16(res[2:], nack)
	}
	return out
}

// checkRequestSize is checkRpcRequestSize. It compares the whole body with
// the size of a KMS request, the RPC part included, as the C code does.
func checkRequestSize(st *state, body []byte) bool {
	le := binary.LittleEndian
	if len(body) < 8 {
		return false
	}
	head := requestSize
	if le.Uint16(body[4:]) == st.ndr64Ctx {
		head = request64Size
	}
	if len(body) < requestSizes[0]+head {
		return false
	}
	version := le.Uint32(body[head:])
	major := uint16(version>>16) - 4
	if major >= uint16(len(requestSizes)) || version&0xffff != 0 {
		return false
	}
	return len(body) >= requestSizes[major]
}

// request is rpcRequest. It returns the body of the response PDU, or the
// body of a fault, which is faultSize bytes long with the header.
func (s *Server) request(st *state, body []byte, valid bool, ip string) []byte {
	le := binary.LittleEndian
	if len(body) < 8 {
		return fault(ncaUnknownInterface)
	}
	ctx := le.Uint16(body[4:])
	var data []byte
	var ndr64 bool
	switch ctx {
	case st.ndrCtx:
		data = body[min(requestSize, len(body)):]
	case st.ndr64Ctx:
		data, ndr64 = body[min(request64Size, len(body)):], true
	default:
		return fault(ncaUnknownInterface)
	}

	status := uint32(kmsd.ErrInvalidData)
	var resp []byte
	if valid && s.Handler != nil {
		var err error
		resp, err = s.Handler.Respond(data, ip)
		var h kmsd.HRESULT
		switch {
		case errors.As(err, &h):
			status, resp = uint32(h), nil
		case err != nil || len(resp) == 0:
			status, resp = uint32(kmsd.ErrInvalidData), nil
		default:
			status = 0
		}
	}

	out := make([]byte, 8, 8+48+len(resp))
	le.PutUint16(out[4:], ctx)
	if !ndr64 {
		if resp == nil {
			out = le.AppendUint32(out, 0)
			out = le.AppendUint32(out, 0)
		} else {
			out = le.AppendUint32(out, uint32(len(resp)))
			out = le.AppendUint32(out, dataSizeMax)
			out = le.AppendUint32(out, uint32(len(resp)))
			out = append(out, resp...)
		}
	} else {
		if resp == nil {
			out = le.AppendUint64(out, 0)
			out = le.AppendUint64(out, 0)
		} else {
			out = le.AppendUint64(out, uint64(len(resp)))
			out = le.AppendUint64(out, dataSizeMax)
			out = le.AppendUint64(out, uint64(len(resp)))
			out = append(out, resp...)
		}
	}
	out = le.AppendUint32(out, status)
	if s.OnResponse != nil {
		s.OnResponse(status)
	}
	// Windows pads the stub data to 4 bytes with zeros, and so does vlmcsd.
	for (len(out)-8)%4 != 0 {
		out = append(out, 0)
	}
	le.PutUint32(out[0:], uint32(len(out)-8))
	return out
}

// fault is SendError: the body of a fault PDU, padded to the size that
// rpcServer reads as a fault.
func fault(code uint32) []byte {
	out := make([]byte, faultSize)
	binary.LittleEndian.PutUint32(out[0:], faultSize)
	binary.LittleEndian.PutUint32(out[8:], code)
	return out
}

func (s *Server) onBind(syntax string) {
	if s.OnBind != nil {
		s.OnBind(syntax)
	}
}
