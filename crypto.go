package kmsd

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"github.com/kenshaw/kmsd/rijndael"
)

// The keys of crypto.c, copied as D18 permits. They are public: every KMS
// client holds them.
var (
	// keyV4 is AesKeyV4, a key of 160 bits for the CBC-MAC of V4.
	keyV4 = []byte{0x05, 0x3D, 0x83, 0x07, 0xF9, 0xE5, 0xF0, 0x88, 0xEB, 0x5E, 0xA6, 0x68, 0x6C, 0xF0, 0x37, 0xC7, 0xE4, 0xEF, 0xD2, 0xD6}
	// keyV5 is AesKeyV5.
	keyV5 = []byte{0xCD, 0x7E, 0x79, 0x6F, 0x2A, 0xB2, 0x5D, 0xCB, 0x55, 0xFF, 0xC8, 0xEF, 0x83, 0x64, 0xC4, 0x70}
	// keyV6 is AesKeyV6.
	keyV6 = []byte{0xA9, 0x4A, 0x41, 0x95, 0xE2, 0x01, 0x43, 0x2D, 0x9B, 0xCB, 0x46, 0x04, 0x05, 0xD8, 0x4A, 0x21}
)

// The constants of the time slot of the V6 HMAC, TIME_C1, TIME_C2 and
// TIME_C3 in kms.h.
const (
	timeC1 = 0x00000022816889BD
	timeC2 = 0x000000208CBAB5ED
	timeC3 = 0x3156CD5AC628477A
)

// blockFor returns the cipher of a major version: the V6 form of Rijndael
// for version 6 and above, and AES-128 below.
func blockFor(major uint16) cipher.Block {
	if major > 5 {
		c, err := rijndael.NewV6(keyV6)
		if err != nil {
			panic(err)
		}
		return c
	}
	c, err := aes.NewCipher(keyV5)
	if err != nil {
		panic(err)
	}
	return c
}

// cmacV4 is AesCmacV4: a CBC-MAC with Rijndael and the key of V4, which pads
// the message with 0x80 and then zeros to a whole block. A message of whole
// blocks gets one more block of pad.
func cmacV4(msg []byte) [macSize]byte {
	c, err := rijndael.New(keyV4)
	if err != nil {
		panic(err)
	}
	var mac [macSize]byte
	n := len(msg)/rijndael.BlockSize + 1
	padded := make([]byte, n*rijndael.BlockSize)
	copy(padded, msg)
	padded[len(msg)] = 0x80
	for i := 0; i < len(padded); i += rijndael.BlockSize {
		for j := range mac {
			mac[j] ^= padded[i+j]
		}
		c.Encrypt(mac[:], mac[:])
	}
	return mac
}

// encryptCBC is AesEncryptCbc. It pads data with 1 to 16 bytes, each the
// count of the pad, and encrypts it in CBC mode from iv. A nil iv is a zero
// IV. It returns the padded and encrypted data.
func encryptCBC(b cipher.Block, iv, data []byte) []byte {
	pad := aes.BlockSize - len(data)%aes.BlockSize
	out := make([]byte, len(data)+pad)
	copy(out, data)
	for i := len(data); i < len(out); i++ {
		out[i] = byte(pad)
	}
	if iv == nil {
		iv = make([]byte, aes.BlockSize)
	}
	cipher.NewCBCEncrypter(b, iv).CryptBlocks(out, out)
	return out
}

// decryptCBC is AesDecryptCbc with a nil IV. It decrypts data in place in
// CBC mode from a zero IV. The length of data is a whole count of blocks.
func decryptCBC(b cipher.Block, data []byte) {
	cipher.NewCBCDecrypter(b, make([]byte, aes.BlockSize)).CryptBlocks(data, data)
}

// v6HMAC is CreateV6Hmac. data is the part of a V6 response that the server
// encrypts, from the IV to the end of the HMAC, before the pad. It computes
// the HMAC over data without its last 16 bytes, keyed from the time slot of
// the client time in the response, and returns the low 16 bytes. tolerance is
// 0 to make an HMAC, and a client tries -1, 0 and 1 to check one.
func v6HMAC(data []byte, tolerance int64) [hmacSize]byte {
	end := len(data)
	ft := binary.LittleEndian.Uint64(data[end-v6PostEPIDSize+16:])
	// The time slot changes every 4.11 hours, and the arithmetic wraps as the
	// uint64_t of the C code does.
	slot := ft/timeC1*timeC2 + timeC3 + uint64(tolerance)*timeC1
	var le [8]byte
	binary.LittleEndian.PutUint64(le[:], slot)
	key := sha256.Sum256(le[:])
	m := hmac.New(sha256.New, key[16:])
	m.Write(data[:end-hmacSize])
	var out [hmacSize]byte
	copy(out[:], m.Sum(nil)[16:])
	return out
}

// checkPadding is the check of the padding in DecryptResponseV6. It returns
// the count of pad bytes.
func checkPadding(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, fmt.Errorf("checking the padding of an empty response: %w", ErrPadding)
	}
	pad := int(data[len(data)-1])
	if pad == 0 || pad > aes.BlockSize || pad > len(data) {
		return 0, fmt.Errorf("checking a pad of %d bytes: %w", pad, ErrPadding)
	}
	for _, b := range data[len(data)-pad:] {
		if int(b) != pad {
			return 0, fmt.Errorf("checking a pad of %d bytes: %w", pad, ErrPadding)
		}
	}
	return pad, nil
}
