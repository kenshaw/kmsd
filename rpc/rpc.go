// Package rpc implements the subset of connection oriented DCE/RPC that KMS
// uses: the bind and the alter-context with NDR32, NDR64 and bind time
// feature negotiation (BTFN), and a request with operation number 0 (D7). It
// does not reassemble fragments, as vlmcsd does not (D20).
//
// The code ports rpc.c of vlmcsd at the reference commit (D1).
package rpc

import (
	"encoding/binary"
	"fmt"
	"io"
)

// The packet types, RPC_PT_* in rpc.h.
const (
	PTRequest          = 0
	PTResponse         = 2
	PTFault            = 3
	PTBindReq          = 11
	PTBindAck          = 12
	PTAlterContextReq  = 14
	PTAlterContextResp = 15
)

// The packet flags, RPC_PF_* in rpc.h.
const (
	PFFirst         = 1
	PFLast          = 2
	PFCancelPending = 4
	PFReserved      = 8
	PFMultiplex     = 16
	PFNotExec       = 32
	PFMaybe         = 64
	PFObject        = 128
)

// The results of a presentation context in a bind ack, RPC_BIND_* in rpc.h.
const (
	bindAccept = 0
	bindNack   = 2
	bindAck    = 3
)

// The reasons of a refused context, from rpc.h.
const (
	// syntaxUnsupported is RPC_SYNTAX_UNSUPPORTED.
	syntaxUnsupported = 2
	// abstractSyntaxUnsupported is RPC_ABSTRACTSYNTAX_UNSUPPORTED.
	abstractSyntaxUnsupported = 1
)

// The features that BTFN can ask for, RPC_BTFN_* in rpc.h.
const (
	btfnSecContextMultiplex = 1
	btfnKeepOrphan          = 2
)

// The codes of a fault, RPC_NCA_* in rpc.h.
const (
	// ncaUnknownInterface is RPC_NCA_UNK_IF.
	ncaUnknownInterface = 0x1c010003
)

// The sizes of the PDUs, from the structs of rpc.h and kms.h.
const (
	// HeaderSize is sizeof(RPC_HEADER).
	HeaderSize = 16
	// requestSize is sizeof(RPC_REQUEST): the alloc hint, the context, the
	// operation and the two NDR32 lengths.
	requestSize = 16
	// request64Size is sizeof(RPC_REQUEST64) with the NDR64 lengths.
	request64Size = 24
	// MaxKMSRequestSize is MAX_REQUEST_SIZE in kms.h, the size of a V6
	// request.
	MaxKMSRequestSize = 260
	// MaxRequestBody is the largest body of a PDU that the server reads,
	// MAX_REQUEST_SIZE plus sizeof(RPC_REQUEST64) in rpcServer. A longer PDU
	// closes the connection (D15).
	MaxRequestBody = MaxKMSRequestSize + request64Size
	// bindRequestSize is sizeof(RPC_BIND_REQUEST), which holds one context.
	bindRequestSize = 12 + ctxItemSize
	// ctxItemSize is sizeof(struct CtxItem).
	ctxItemSize = 44
	// bindResponseSize is sizeof(RPC_BIND_RESPONSE) with no result.
	bindResponseSize = 20
	// ctxResultSize is sizeof(struct CtxResults).
	ctxResultSize = 24
	// faultSize is the size that SendError returns, which rpcServer reads as
	// a fault.
	faultSize = 32
	// maxFrag is the fragment size that the client offers, 5840.
	maxFrag = 5840
	// dataSizeMax is the maximum size of the stub data in a response.
	dataSizeMax = 0x00020000
	// dataRepresentation is the data representation of every header: little
	// endian, ASCII and IEEE floating point. It is BE32(0x10000000).
	dataRepresentation = 0x00000010
	// firstCallID is the call ID that the C code starts with, as Windows
	// does.
	firstCallID = 2
	// invalidContext is RPC_INVALID_CTX.
	invalidContext = 0xffff
)

// The KMS versions and the sizes of their requests, _Versions in rpc.c.
var requestSizes = [3]int{252, 260, 260}

// The GUIDs of rpc.c, in the order of the bytes on the wire. Copied as D18
// permits.
var (
	// transferSyntaxNDR32 is TransferSyntaxNDR32.
	transferSyntaxNDR32 = [16]byte{0x04, 0x5D, 0x88, 0x8A, 0xEB, 0x1C, 0xC9, 0x11, 0x9F, 0xE8, 0x08, 0x00, 0x2B, 0x10, 0x48, 0x60}
	// interfaceUUID is InterfaceUuid, the KMS interface.
	interfaceUUID = [16]byte{0x75, 0x21, 0xc8, 0x51, 0x4e, 0x84, 0x50, 0x47, 0xB0, 0xD8, 0xEC, 0x25, 0x55, 0x55, 0xBC, 0x06}
	// transferSyntaxNDR64 is TransferSyntaxNDR64.
	transferSyntaxNDR64 = [16]byte{0x33, 0x05, 0x71, 0x71, 0xba, 0xbe, 0x37, 0x49, 0x83, 0x19, 0xb5, 0xdb, 0xef, 0x9c, 0xcc, 0x36}
	// btfn is BindTimeFeatureNegotiation. Only its first 8 bytes name it, and
	// the next 2 bytes hold the features that the client asks for.
	btfn = [16]byte{0x2c, 0x1c, 0xb7, 0x6c, 0x12, 0x98, 0x40, 0x45, 0x03, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
)

// header is RPC_HEADER.
type header struct {
	versionMajor, versionMinor uint8
	packetType, packetFlags    uint8
	dataRepresentation         uint32
	fragLength, authLength     uint16
	callID                     uint32
}

func (h *header) read(b []byte) {
	le := binary.LittleEndian
	h.versionMajor, h.versionMinor = b[0], b[1]
	h.packetType, h.packetFlags = b[2], b[3]
	h.dataRepresentation = le.Uint32(b[4:])
	h.fragLength = le.Uint16(b[8:])
	h.authLength = le.Uint16(b[10:])
	h.callID = le.Uint32(b[12:])
}

func (h *header) put(b []byte) {
	le := binary.LittleEndian
	b[0], b[1] = h.versionMajor, h.versionMinor
	b[2], b[3] = h.packetType, h.packetFlags
	le.PutUint32(b[4:], h.dataRepresentation)
	le.PutUint16(b[8:], h.fragLength)
	le.PutUint16(b[10:], h.authLength)
	le.PutUint32(b[12:], h.callID)
}

// newHeader is createRpcHeader: a PDU in one fragment.
func newHeader(packetType uint8, size uint16, callID uint32) header {
	return header{
		versionMajor:       5,
		packetType:         packetType,
		packetFlags:        PFFirst | PFLast,
		dataRepresentation: dataRepresentation,
		fragLength:         size,
		callID:             callID,
	}
}

func readHeader(r io.Reader) (header, error) {
	var b [HeaderSize]byte
	var h header
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return h, err
	}
	h.read(b[:])
	return h, nil
}

// StatusError is a status of DCE/RPC, one of the RPC_S_* codes of rpc.h.
type StatusError uint32

// The statuses that the client returns, from rpc.h.
const (
	ErrCommFailure     StatusError = 1820
	ErrProtocolError   StatusError = 1728
	ErrUnknownAuthn    StatusError = 1741
	ErrCannotSupport   StatusError = 1764
	ErrInvalidVersion  StatusError = 1756
	ErrCallCancelled   StatusError = 1818
	ErrContextDamaged  StatusError = 1777
	ErrUnsupportedSyn  StatusError = 1730
	ErrNoProtocolSeqs  StatusError = 1719
	ErrServerNoContext StatusError = ncaUnknownInterface
)

// Error satisfies the error interface.
func (s StatusError) Error() string {
	return fmt.Sprintf("the RPC call failed with status %d (0x%08X)", uint32(s), uint32(s))
}
