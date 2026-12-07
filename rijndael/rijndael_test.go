package rijndael

import (
	"bytes"
	"crypto/aes"
	"encoding/hex"
	"errors"
	"math/rand/v2"
	"testing"

	"github.com/kenshaw/kmsd/internal/oracle"
)

// knownAnswers returns the lines of one kind from the vectors that the C
// oracle wrote (D13, D21).
func knownAnswers(t *testing.T, kind string) [][]string {
	t.Helper()
	out, err := oracle.KnownAnswers(kind)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatalf("the known answers hold no line of kind %q", kind)
	}
	return out
}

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

// TestTheKnownAnswersOfTheOracle checks every block vector of crypto.c: the
// V4 key, the V5 key, the V6 key, and three other keys.
func TestTheKnownAnswersOfTheOracle(t *testing.T) {
	t.Parallel()
	for _, v := range knownAnswers(t, "block") {
		key, plain, want := unhex(t, v[0]), unhex(t, v[2]), unhex(t, v[3])
		newCipher := New
		if v[1] == "1" {
			newCipher = NewV6
		}
		c, err := newCipher(key)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]byte, BlockSize)
		c.Encrypt(got, plain)
		if !bytes.Equal(got, want) {
			t.Errorf("key %s, v6 %s: encrypting %x gave %x, and the oracle gave %x", v[0], v[1], plain, got, want)
		}
		c.Decrypt(got, got)
		if !bytes.Equal(got, plain) {
			t.Errorf("key %s, v6 %s: decrypting %x gave %x, and want %x", v[0], v[1], want, got, plain)
		}
	}
}

// TestA16ByteKeyIsAES checks that the cipher with a key of 16 bytes and no
// change of V6 is standard AES-128, as crypto/aes computes it.
func TestA16ByteKeyIsAES(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		key, block := make([]byte, KeySize), make([]byte, BlockSize)
		for i := range key {
			key[i] = byte(r.Uint32())
		}
		for i := range block {
			block[i] = byte(r.Uint32())
		}
		ours, err := New(key)
		if err != nil {
			t.Fatal(err)
		}
		theirs, err := aes.NewCipher(key)
		if err != nil {
			t.Fatal(err)
		}
		got, want := make([]byte, BlockSize), make([]byte, BlockSize)
		ours.Encrypt(got, block)
		theirs.Encrypt(want, block)
		if !bytes.Equal(got, want) {
			t.Fatalf("key %x: encrypting %x gave %x, and crypto/aes gave %x", key, block, got, want)
		}
	}
}

func TestTheKeySizeIsChecked(t *testing.T) {
	t.Parallel()
	for _, n := range []int{0, 15, 17, 19, 21, 24, 32} {
		if _, err := New(make([]byte, n)); !errors.Is(err, ErrKeySize) {
			t.Errorf("New with %d bytes: got %v, and want ErrKeySize", n, err)
		}
	}
	if _, err := NewV6(make([]byte, KeySizeV4)); !errors.Is(err, ErrKeySize) {
		t.Errorf("NewV6 with 20 bytes: got %v, and want ErrKeySize", err)
	}
}

// FuzzDecryptReversesEncrypt checks each form of the cipher with any key and
// any block.
func FuzzDecryptReversesEncrypt(f *testing.F) {
	f.Add(make([]byte, KeySizeV4), make([]byte, BlockSize))
	f.Fuzz(func(t *testing.T, key, block []byte) {
		if len(block) < BlockSize {
			return
		}
		var ciphers []*Cipher
		if len(key) >= KeySizeV4 {
			c, _ := New(key[:KeySizeV4])
			ciphers = append(ciphers, c)
		}
		if len(key) >= KeySize {
			c, _ := New(key[:KeySize])
			v6, _ := NewV6(key[:KeySize])
			ciphers = append(ciphers, c, v6)
		}
		for _, c := range ciphers {
			out := make([]byte, BlockSize)
			c.Encrypt(out, block)
			c.Decrypt(out, out)
			if !bytes.Equal(out, block[:BlockSize]) {
				t.Fatalf("key %x: the round trip of %x gave %x", key, block[:BlockSize], out)
			}
		}
	})
}
