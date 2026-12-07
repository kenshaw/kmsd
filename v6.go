package kmsd

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
)

// DefaultHWID is the HWID of a V6 response when the configuration sets none,
// HWID in config.h.
var DefaultHWID = [hwidSize]byte{0x3A, 0x1C, 0x04, 0x96, 0x00, 0xB6, 0x00, 0x76}

// responseV6 is CreateResponseV6, for V5 and V6. req is a request of at
// least RequestV6Size bytes.
func (p *Policy) responseV6(req []byte, ip string) ([]byte, error) {
	major := binary.LittleEndian.Uint16(req[2:])
	v6 := major > 5
	block := blockFor(major)
	// Decrypt from the IV with a zero IV. The first block becomes the
	// decryption of the IV, and the rest the base request and its pad.
	plain := make([]byte, v6DecryptSize)
	copy(plain, req[versionSize:versionSize+v6DecryptSize])
	decryptCBC(block, plain)
	decIV := plain[:ivSize]
	var base Request
	if err := base.UnmarshalBinary(plain[ivSize:]); err != nil {
		return nil, err
	}

	var random, iv [ivSize]byte
	if err := p.random16(random[:]); err != nil {
		return nil, err
	}
	hash := sha256.Sum256(random[:])
	hwid := DefaultHWID
	if v6 {
		// In V6 the IV of the response is random.
		if err := p.random16(iv[:]); err != nil {
			return nil, err
		}
	} else {
		// In V5 the IV of the response is the decrypted IV of the request,
		// so that it encrypts to the IV of the request.
		copy(iv[:], decIV)
	}
	for i := range random {
		random[i] ^= decIV[i]
	}

	resp, err := p.Base(&base, &hwid, ip)
	if err != nil {
		return nil, err
	}

	// Both versions copy the version of the request, as it arrived.
	out := make([]byte, 0, MaxResponseSize)
	out = append(out, req[:versionSize]...)
	out = append(out, iv[:]...)
	out = resp.appendVariable(out)
	out = append(out, random[:]...)
	out = append(out, hash[:]...)
	if v6 {
		out = append(out, hwid[:]...)
		out = append(out, decIV...)
		out = append(out, make([]byte, hmacSize)...)
		mac := v6HMAC(out[versionSize:], 0)
		copy(out[len(out)-hmacSize:], mac[:])
	}
	enc := encryptCBC(block, nil, out[versionSize:])
	return append(out[:versionSize], enc...), nil
}

// NewRequestV6 is CreateRequestV6, for V5 and V6 by the version of base. It
// encrypts the base request with a random IV from rnd.
func NewRequestV6(base *Request, rnd io.Reader) ([]byte, error) {
	var iv [ivSize]byte
	if _, err := io.ReadFull(rnd, iv[:]); err != nil {
		return nil, fmt.Errorf("reading the random IV of a request: %w", err)
	}
	plain, _ := base.AppendBinary(make([]byte, 0, RequestSize))
	out := binary.LittleEndian.AppendUint16(make([]byte, 0, RequestV6Size), base.MinorVer)
	out = binary.LittleEndian.AppendUint16(out, base.MajorVer)
	out = append(out, iv[:]...)
	return append(out, encryptCBC(blockFor(base.MajorVer), iv[:], plain)...), nil
}

// DecryptResponseV6 is DecryptResponseV6 of kms.c, for V5 and V6. It
// decrypts the response resp to the request req, which NewRequestV6 made,
// and checks it. The HWID is zero for V5.
func DecryptResponseV6(resp, req []byte) (*Response, [hwidSize]byte, Result, error) {
	var hwid [hwidSize]byte
	res := allTrue()
	res.EffectiveResponseSize = len(resp)
	if len(resp) < versionSize+ivSize || (len(resp)-versionSize)%ivSize != 0 {
		res.DecryptSuccess = false
		return nil, hwid, res, fmt.Errorf("decrypting a response of %d bytes: %w", len(resp), ErrShort)
	}
	if len(req) < RequestV6Size {
		return nil, hwid, res, fmt.Errorf("reading a request of %d bytes: %w", len(req), ErrShort)
	}
	major := binary.LittleEndian.Uint16(resp[2:])
	v6 := major > 5
	block := blockFor(major)
	raw := bytes.Clone(resp)
	decryptCBC(block, raw[versionSize:])
	if _, err := checkPadding(raw); err != nil {
		res.DecryptSuccess = false
		return nil, hwid, res, err
	}

	var r Response
	n, err := r.readVariable(raw[v6UnencryptedSize:])
	if err != nil {
		return nil, hwid, res, err
	}
	post := raw[v6UnencryptedSize+n:]
	need := v5PostEPIDSize - v4PostEPIDSize
	if v6 {
		need = v6PostEPIDSize - v4PostEPIDSize
	}
	if len(post) < need {
		return nil, hwid, res, fmt.Errorf("reading the end of a response of %d bytes: %w", len(resp), ErrShort)
	}
	randomXored, hash := post[:ivSize], post[ivSize:ivSize+hashSize]

	plain := make([]byte, v6DecryptSize)
	copy(plain, req[versionSize:versionSize+v6DecryptSize])
	decryptCBC(blockFor(binary.LittleEndian.Uint16(req[2:])), plain)
	decIV := plain[:ivSize]
	var base Request
	if err := base.UnmarshalBinary(plain[ivSize:]); err != nil {
		return nil, hwid, res, err
	}

	reqVersion := binary.LittleEndian.Uint32(req)
	res.VersionOK = reqVersion == uint32(r.MajorVer)<<16|uint32(r.MinorVer) &&
		reqVersion == binary.LittleEndian.Uint32(raw) &&
		reqVersion == base.Version()
	res.PIDLengthOK = pidLengthOK(r.PIDSize, rawPID(raw[v6PreEPIDSize:], r.PIDSize))
	res.TimeStampOK = r.ClientTime == base.ClientTime
	res.ClientMachineIDOK = r.CMID == base.CMID

	var key [ivSize]byte
	for i := range key {
		key[i] = decIV[i] ^ randomXored[i]
	}
	verify := sha256.Sum256(key[:])
	res.HashOK = bytes.Equal(hash, verify[:])

	respIV := raw[versionSize:v6UnencryptedSize]
	if v6 {
		res.CorrectResponseSize = v6UnencryptedSize + v4PreEPIDSize + v6PostEPIDSize + int(r.PIDSize)
		copy(hwid[:], post[ivSize+hashSize:])
		xored := post[ivSize+hashSize+hwidSize : ivSize+hashSize+hwidSize+ivSize]
		res.IVsOK = bytes.Equal(xored, decIV)
		res.IVNotSuspicious = !bytes.Equal(decIV, respIV)
		res.HMACOK = false
		if res.CorrectResponseSize <= len(raw) && res.CorrectResponseSize >= versionSize+v6PostEPIDSize {
			got := raw[res.CorrectResponseSize-hmacSize : res.CorrectResponseSize]
			for tolerance := int64(-1); tolerance < 2 && !res.HMACOK; tolerance++ {
				mac := v6HMAC(raw[versionSize:res.CorrectResponseSize], tolerance)
				res.HMACOK = hmac.Equal(mac[:], got)
			}
		}
	} else {
		res.CorrectResponseSize = v6UnencryptedSize + v4PreEPIDSize + v5PostEPIDSize + int(r.PIDSize)
		res.IVsOK = bytes.Equal(decIV, respIV)
	}
	// The size after encryption, with the pad.
	res.CorrectResponseSize += (^(res.CorrectResponseSize - versionSize) & 0xf) + 1
	return &r, hwid, res, nil
}

// DecryptRequestV6 returns the base request of a V5 or V6 request, as the
// server reads it in CreateResponseV6.
func DecryptRequestV6(req []byte) (*Request, error) {
	if len(req) < RequestV6Size {
		return nil, fmt.Errorf("reading a request of %d bytes: %w", len(req), ErrShort)
	}
	plain := make([]byte, v6DecryptSize)
	copy(plain, req[versionSize:versionSize+v6DecryptSize])
	decryptCBC(blockFor(binary.LittleEndian.Uint16(req[2:])), plain)
	var base Request
	if err := base.UnmarshalBinary(plain[ivSize:]); err != nil {
		return nil, err
	}
	return &base, nil
}
