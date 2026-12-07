package kmsd

import (
	"encoding/binary"
	"fmt"
	"unicode/utf16"
)

// The sizes of the messages, from kms.h.
const (
	// RequestSize is sizeof(REQUEST), the base request.
	RequestSize = 236
	// RequestV4Size is sizeof(REQUEST_V4): the base request and its MAC.
	RequestV4Size = RequestSize + macSize
	// RequestV6Size is sizeof(REQUEST_V6), which is also the size of a V5
	// request: the version, the IV, the base request and 4 bytes of pad.
	RequestV6Size = versionSize + ivSize + RequestSize + requestPad
	// MaxResponseSize is MAX_RESPONSE_SIZE.
	MaxResponseSize = 384
	// PIDBufferSize is PID_BUFFER_SIZE, the count of UTF-16 units that the
	// ePID of a response can hold, the terminating zero included.
	PIDBufferSize = 64
	// WorkstationNameBuffer is WORKSTATION_NAME_BUFFER.
	WorkstationNameBuffer = 64
)

const (
	versionSize = 4
	ivSize      = 16
	macSize     = 16
	hashSize    = 32
	hwidSize    = 8
	hmacSize    = 16
	requestPad  = 4
	// v4PreEPIDSize is V4_PRE_EPID_SIZE: the version and PIDSize.
	v4PreEPIDSize = versionSize + 4
	// v4PostEPIDSize is V4_POST_EPID_SIZE: the CMID, the client time, the
	// count and the two intervals.
	v4PostEPIDSize = 16 + 8 + 4 + 4 + 4
	// v5PostEPIDSize is V5_POST_EPID_SIZE: V4 and the random bytes and the
	// hash.
	v5PostEPIDSize = v4PostEPIDSize + ivSize + hashSize
	// v6PostEPIDSize is V6_POST_EPID_SIZE: V5 and the HWID, the XOR of the
	// IVs and the HMAC.
	v6PostEPIDSize = v5PostEPIDSize + hwidSize + ivSize + hmacSize
	// v6DecryptSize is V6_DECRYPT_SIZE: the IV, the base request and the pad.
	v6DecryptSize = ivSize + RequestSize + requestPad
	// v6UnencryptedSize is V6_UNENCRYPTED_SIZE: the version and the IV.
	v6UnencryptedSize = versionSize + ivSize
	// v6PreEPIDSize is V6_PRE_EPID_SIZE.
	v6PreEPIDSize = v6UnencryptedSize + v4PreEPIDSize
)

// Request is the base request of every version, REQUEST in kms.h.
type Request struct {
	MinorVer, MajorVer uint16
	// VMInfo is 1 when the client is a virtual machine.
	VMInfo uint32
	// LicenseStatus is the state of the license, from 0 to 6.
	LicenseStatus uint32
	// BindingExpiration is the time in minutes until the state expires.
	BindingExpiration uint32
	AppID             GUID
	ActID             GUID
	KMSID             GUID
	CMID              GUID
	// NPolicy is the least count of clients that the product needs.
	NPolicy uint32
	// ClientTime is the time of the client as a FILETIME.
	ClientTime uint64
	CMIDPrev   GUID
	// WorkstationName holds the name of the client in UTF-16.
	WorkstationName [WorkstationNameBuffer]uint16
}

// Version returns the version as one value, the major part above the minor.
func (r *Request) Version() uint32 { return uint32(r.MajorVer)<<16 | uint32(r.MinorVer) }

// Workstation returns the name of the client up to its terminating zero.
func (r *Request) Workstation() string { return decodeUTF16(r.WorkstationName[:]) }

// SetWorkstation sets the name of the client. A name longer than 63 units of
// UTF-16 is cut, as utf8_to_ucs2 in helpers.c cuts it.
func (r *Request) SetWorkstation(name string) {
	r.WorkstationName = [WorkstationNameBuffer]uint16{}
	u := utf16.Encode([]rune(name))
	copy(r.WorkstationName[:WorkstationNameBuffer-1], u)
}

// AppendBinary appends the request in its wire format.
func (r *Request) AppendBinary(b []byte) ([]byte, error) {
	le := binary.LittleEndian
	b = le.AppendUint16(b, r.MinorVer)
	b = le.AppendUint16(b, r.MajorVer)
	b = le.AppendUint32(b, r.VMInfo)
	b = le.AppendUint32(b, r.LicenseStatus)
	b = le.AppendUint32(b, r.BindingExpiration)
	b = append(b, r.AppID[:]...)
	b = append(b, r.ActID[:]...)
	b = append(b, r.KMSID[:]...)
	b = append(b, r.CMID[:]...)
	b = le.AppendUint32(b, r.NPolicy)
	b = le.AppendUint64(b, r.ClientTime)
	b = append(b, r.CMIDPrev[:]...)
	for _, u := range r.WorkstationName {
		b = le.AppendUint16(b, u)
	}
	return b, nil
}

// UnmarshalBinary reads a request from the first RequestSize bytes of b.
func (r *Request) UnmarshalBinary(b []byte) error {
	if len(b) < RequestSize {
		return fmt.Errorf("reading a request of %d bytes: %w", len(b), ErrShort)
	}
	le := binary.LittleEndian
	r.MinorVer = le.Uint16(b[0:])
	r.MajorVer = le.Uint16(b[2:])
	r.VMInfo = le.Uint32(b[4:])
	r.LicenseStatus = le.Uint32(b[8:])
	r.BindingExpiration = le.Uint32(b[12:])
	copy(r.AppID[:], b[16:])
	copy(r.ActID[:], b[32:])
	copy(r.KMSID[:], b[48:])
	copy(r.CMID[:], b[64:])
	r.NPolicy = le.Uint32(b[80:])
	r.ClientTime = le.Uint64(b[84:])
	copy(r.CMIDPrev[:], b[92:])
	for i := range r.WorkstationName {
		r.WorkstationName[i] = le.Uint16(b[108+2*i:])
	}
	return nil
}

// Response is the base response of every version, RESPONSE in kms.h.
type Response struct {
	MinorVer, MajorVer uint16
	// PIDSize is the size of the ePID in bytes, the terminating zero
	// included.
	PIDSize uint32
	// KMSPID holds the ePID in UTF-16.
	KMSPID [PIDBufferSize]uint16
	CMID   GUID
	// ClientTime is the time of the client, copied from the request.
	ClientTime uint64
	// Count is the count of active clients that the server claims.
	Count uint32
	// ActivationInterval is the time in minutes after which a client that
	// failed tries again.
	ActivationInterval uint32
	// RenewalInterval is the time in minutes after which a client renews.
	RenewalInterval uint32
}

// EPID returns the ePID up to its terminating zero.
func (r *Response) EPID() string { return decodeUTF16(r.KMSPID[:]) }

// SetEPID sets the ePID and PIDSize, as getEpidFromString in kms.c does.
func (r *Response) SetEPID(epid string) error {
	u := utf16.Encode([]rune(epid))
	if len(u) > PIDBufferSize-1 {
		return fmt.Errorf("setting the ePID %q: %w", epid, ErrEPID)
	}
	r.KMSPID = [PIDBufferSize]uint16{}
	copy(r.KMSPID[:], u)
	r.PIDSize = uint32(len(u)+1) << 1
	return nil
}

// appendVariable appends the response in the variable form of the wire: the
// ePID takes PIDSize bytes and not the whole buffer.
func (r *Response) appendVariable(b []byte) []byte {
	le := binary.LittleEndian
	b = le.AppendUint16(b, r.MinorVer)
	b = le.AppendUint16(b, r.MajorVer)
	b = le.AppendUint32(b, r.PIDSize)
	for i := 0; i < int(r.PIDSize)/2 && i < PIDBufferSize; i++ {
		b = le.AppendUint16(b, r.KMSPID[i])
	}
	b = append(b, r.CMID[:]...)
	b = le.AppendUint64(b, r.ClientTime)
	b = le.AppendUint32(b, r.Count)
	b = le.AppendUint32(b, r.ActivationInterval)
	b = le.AppendUint32(b, r.RenewalInterval)
	return b
}

// readVariable reads a response in the variable form. It returns the count
// of bytes that it read. A PIDSize larger than the buffer is read as the
// size of the buffer, as DecryptResponseV4 does.
func (r *Response) readVariable(b []byte) (int, error) {
	if len(b) < v4PreEPIDSize {
		return 0, fmt.Errorf("reading a response of %d bytes: %w", len(b), ErrShort)
	}
	le := binary.LittleEndian
	r.MinorVer = le.Uint16(b[0:])
	r.MajorVer = le.Uint16(b[2:])
	r.PIDSize = le.Uint32(b[4:])
	pid := min(int(r.PIDSize), PIDBufferSize*2)
	if len(b) < v4PreEPIDSize+pid+v4PostEPIDSize {
		return 0, fmt.Errorf("reading a response of %d bytes with an ePID of %d bytes: %w", len(b), pid, ErrShort)
	}
	r.KMSPID = [PIDBufferSize]uint16{}
	for i := range pid / 2 {
		r.KMSPID[i] = le.Uint16(b[v4PreEPIDSize+2*i:])
	}
	// The C client makes sure that the ePID ends in a zero.
	r.KMSPID[PIDBufferSize-1] = 0
	p := b[v4PreEPIDSize+pid:]
	copy(r.CMID[:], p[0:])
	r.ClientTime = le.Uint64(p[16:])
	r.Count = le.Uint32(p[24:])
	r.ActivationInterval = le.Uint32(p[28:])
	r.RenewalInterval = le.Uint32(p[32:])
	return v4PreEPIDSize + pid + v4PostEPIDSize, nil
}

// pidLengthOK is checkPidLength in kms.c, for a PIDSize and the ePID as it
// arrived.
func pidLengthOK(size uint32, pid []uint16) bool {
	if size > PIDBufferSize<<1 || size < 2 {
		return false
	}
	n := int(size >> 1)
	// With one unit, the loop of the C code wraps and finds the zero at
	// index 0, so it fails.
	if n < 2 || n > len(pid) || pid[n-1] != 0 {
		return false
	}
	for i := range n - 2 {
		if pid[i] == 0 {
			return false
		}
	}
	return true
}

func decodeUTF16(u []uint16) string {
	for i, c := range u {
		if c == 0 {
			return string(utf16.Decode(u[:i]))
		}
	}
	return string(utf16.Decode(u))
}
