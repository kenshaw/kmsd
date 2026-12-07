package kmsd

import (
	"bytes"
	"crypto/aes"
	"encoding/hex"
	"testing"

	"github.com/kenshaw/kmsd/internal/oracle"
	"github.com/kenshaw/kmsd/rijndael"
)

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	if s == "-" {
		return nil
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestTheCMACMatchesTheOracle checks the CBC-MAC of V4 against AesCmacV4,
// for messages of whole blocks and of parts of blocks.
func TestTheCMACMatchesTheOracle(t *testing.T) {
	t.Parallel()
	vectors, err := oracle.KnownAnswers("cmac")
	if err != nil || len(vectors) == 0 {
		t.Fatalf("reading the vectors: %v", err)
	}
	for _, v := range vectors {
		msg, want := unhex(t, v[0]), unhex(t, v[1])
		if got := cmacV4(msg); !bytes.Equal(got[:], want) {
			t.Errorf("the CMAC of %d bytes is %x, and the oracle gave %x", len(msg), got, want)
		}
	}
}

// TestTheCBCMatchesTheOracle checks the CBC mode and its padding against
// AesEncryptCbc, with the keys of V5 and V6, and decrypts the result back.
func TestTheCBCMatchesTheOracle(t *testing.T) {
	t.Parallel()
	vectors, err := oracle.KnownAnswers("cbc")
	if err != nil || len(vectors) == 0 {
		t.Fatalf("reading the vectors: %v", err)
	}
	for _, v := range vectors {
		key, iv, plain, want := unhex(t, v[0]), unhex(t, v[2]), unhex(t, v[3]), unhex(t, v[4])
		var major uint16 = 5
		if v[1] == "1" {
			major = 6
		}
		if !bytes.Equal(key, map[uint16][]byte{5: keyV5, 6: keyV6}[major]) {
			t.Fatalf("the vector holds the key %x, which is not the key of V%d", key, major)
		}
		got := encryptCBC(blockFor(major), iv, plain)
		if !bytes.Equal(got, want) {
			t.Errorf("V%d, %d bytes: got %x, and the oracle gave %x", major, len(plain), got, want)
			continue
		}
		// A decryption with a zero IV gives the plain text after the first
		// block, and the first block XOR the IV.
		dec := bytes.Clone(got)
		decryptCBC(blockFor(major), dec)
		for i := range aes.BlockSize {
			dec[i] ^= iv[i]
		}
		if n, err := checkPadding(dec); err != nil || !bytes.Equal(dec[:len(dec)-n], plain) {
			t.Errorf("V%d, %d bytes: the decryption gave %x and %v", major, len(plain), dec, err)
		}
	}
}

// TestTheV5CipherIsAES checks that V5 uses AES-128 from crypto/aes, and
// that it agrees with the Rijndael package with the same key.
func TestTheV5CipherIsAES(t *testing.T) {
	t.Parallel()
	r, err := rijndael.New(keyV5)
	if err != nil {
		t.Fatal(err)
	}
	block := []byte("0123456789abcdef")
	a, b := make([]byte, 16), make([]byte, 16)
	blockFor(5).Encrypt(a, block)
	r.Encrypt(b, block)
	if !bytes.Equal(a, b) {
		t.Fatalf("crypto/aes gave %x, and rijndael gave %x", a, b)
	}
}

func TestPIDLengthOK(t *testing.T) {
	t.Parallel()
	pid := func(s string) []uint16 {
		out := make([]uint16, PIDBufferSize)
		for i, c := range s {
			out[i] = uint16(c)
		}
		return out
	}
	for _, c := range []struct {
		size uint32
		pid  []uint16
		want bool
	}{
		{8, pid("abc"), true},
		{6, pid("abc"), false},
		{2, pid(""), false},
		{0, pid(""), false},
		{130, pid("abc"), false},
		{8, pid("a\x00c"), false},
	} {
		if got := pidLengthOK(c.size, c.pid); got != c.want {
			t.Errorf("pidLengthOK(%d, %v) = %v, and want %v", c.size, c.pid[:4], got, c.want)
		}
	}
}
