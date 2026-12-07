package kmsd

import (
	"bytes"
	"fmt"
)

// responseV4 is CreateResponseV4. req is a V4 request of at least
// RequestV4Size bytes. The server does not check the MAC of the request, as
// vlmcsd does not.
func (p *Policy) responseV4(req []byte, ip string) ([]byte, error) {
	var base Request
	if err := base.UnmarshalBinary(req); err != nil {
		return nil, err
	}
	resp, err := p.Base(&base, nil, ip)
	if err != nil {
		return nil, err
	}
	out := resp.appendVariable(make([]byte, 0, MaxResponseSize))
	mac := cmacV4(out)
	return append(out, mac[:]...), nil
}

// NewRequestV4 is CreateRequestV4: the base request and its CBC-MAC.
func NewRequestV4(base *Request) []byte {
	out, _ := base.AppendBinary(make([]byte, 0, RequestV4Size))
	mac := cmacV4(out)
	return append(out, mac[:]...)
}

// Result holds the checks that a client makes on a response, RESPONSE_RESULT
// in kms.h. A check that does not apply to a version is true.
type Result struct {
	HashOK            bool
	TimeStampOK       bool
	ClientMachineIDOK bool
	VersionOK         bool
	IVsOK             bool
	DecryptSuccess    bool
	HMACOK            bool
	PIDLengthOK       bool
	// IVNotSuspicious is false when the IV of the request and the IV of the
	// response are equal, which a real KMS host never sends.
	IVNotSuspicious bool
	// EffectiveResponseSize is the size of the response as it arrived.
	EffectiveResponseSize int
	// CorrectResponseSize is the size that the response has by its PIDSize.
	CorrectResponseSize int
}

// OK reports whether every check passed and the size is right.
func (r *Result) OK() bool {
	return r.HashOK && r.TimeStampOK && r.ClientMachineIDOK && r.VersionOK &&
		r.IVsOK && r.DecryptSuccess && r.HMACOK && r.PIDLengthOK &&
		r.IVNotSuspicious && r.EffectiveResponseSize == r.CorrectResponseSize
}

func allTrue() Result {
	return Result{
		HashOK: true, TimeStampOK: true, ClientMachineIDOK: true, VersionOK: true,
		IVsOK: true, DecryptSuccess: true, HMACOK: true, PIDLengthOK: true,
		IVNotSuspicious: true,
	}
}

// DecryptResponseV4 is DecryptResponseV4 of kms.c. It reads the V4 response
// resp to the request req, which NewRequestV4 made, and checks it.
func DecryptResponseV4(resp, req []byte) (*Response, Result, error) {
	var r Response
	n, err := r.readVariable(resp)
	if err != nil {
		return nil, Result{}, err
	}
	if len(resp) < n+macSize {
		return nil, Result{}, fmt.Errorf("reading the MAC of a V4 response of %d bytes: %w", len(resp), ErrShort)
	}
	var base Request
	if err := base.UnmarshalBinary(req); err != nil {
		return nil, Result{}, err
	}
	mac := cmacV4(resp[:n])
	res := allTrue()
	res.PIDLengthOK = pidLengthOK(r.PIDSize, rawPID(resp[v4PreEPIDSize:], r.PIDSize))
	res.VersionOK = r.MajorVer == base.MajorVer && r.MinorVer == base.MinorVer
	res.HashOK = bytes.Equal(mac[:], resp[n:n+macSize])
	res.TimeStampOK = r.ClientTime == base.ClientTime
	res.ClientMachineIDOK = r.CMID == base.CMID
	res.EffectiveResponseSize = len(resp)
	res.CorrectResponseSize = v4PreEPIDSize + v4PostEPIDSize + macSize + int(r.PIDSize)
	return &r, res, nil
}

// rawPID returns the ePID as it arrived, up to the size of the buffer.
func rawPID(b []byte, size uint32) []uint16 {
	n := min(int(size), PIDBufferSize*2, len(b)) / 2
	out := make([]uint16, n)
	for i := range out {
		out[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	return out
}
