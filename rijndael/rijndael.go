// Package rijndael implements the block cipher of KMS, which is Rijndael with
// a block of 16 bytes. It takes a key of 16 bytes, which is AES-128, or of 20
// bytes, which V4 of the protocol uses. NewV6 changes three bytes of the
// round keys, as V6 of the protocol does. Neither form is in crypto/aes. See
// D6.
//
// The code ports crypto.c of vlmcsd at the reference commit (D1).
package rijndael

import "fmt"

// BlockSize is the size of a block in bytes, AES_BLOCK_BYTES in crypto.h.
const BlockSize = 16

// The key sizes that the cipher takes.
const (
	// KeySize is a key of 128 bits, AES_KEY_BYTES in crypto.h.
	KeySize = 16
	// KeySizeV4 is a key of 160 bits, V4_KEY_BYTES in crypto.h.
	KeySizeV4 = 20
)

// maxRounds is the count of rounds for the longest key, 20 bytes.
const maxRounds = KeySizeV4/4 + 6

// Cipher is a Rijndael cipher with one key. It satisfies cipher.Block. It
// holds no state that changes, so more than one goroutine can use it.
type Cipher struct {
	// rounds is the count of rounds, the words of the key plus 6.
	rounds int
	// keys holds the round keys in the order of the bytes of a block, as the
	// array Key of AesCtx holds them in memory.
	keys [(maxRounds + 1) * BlockSize]byte
}

// New returns a cipher for a key of 16 or 20 bytes.
func New(key []byte) (*Cipher, error) {
	if len(key) != KeySize && len(key) != KeySizeV4 {
		return nil, fmt.Errorf("making a cipher with a key of %d bytes: %w", len(key), ErrKeySize)
	}
	return expand(key, false), nil
}

// NewV6 returns a cipher for a key of 16 bytes with the change of V6: after
// the key expansion, byte 0 of round key 4 is XOR 0x73, byte 0 of round key
// 6 is XOR 0x09, and byte 0 of round key 8 is XOR 0xE4. This is the branch
// IsV6 of AesInitKey.
func NewV6(key []byte) (*Cipher, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("making a V6 cipher with a key of %d bytes: %w", len(key), ErrKeySize)
	}
	return expand(key, true), nil
}

// expand is AesInitKey.
func expand(key []byte, v6 bool) *Cipher {
	nk := len(key) / 4
	c := &Cipher{rounds: nk + 6}
	copy(c.keys[:], key)
	for i := nk; i < (c.rounds+1)*4; i++ {
		var t [4]byte
		copy(t[:], c.keys[(i-1)*4:i*4])
		if i%nk == 0 {
			// RotWord, SubWord and the round constant.
			t = [4]byte{sbox[t[1]] ^ rcon[i/nk], sbox[t[2]], sbox[t[3]], sbox[t[0]]}
		}
		for j := range 4 {
			c.keys[i*4+j] = c.keys[(i-nk)*4+j] ^ t[j]
		}
	}
	if v6 {
		c.keys[4*BlockSize] ^= 0x73
		c.keys[6*BlockSize] ^= 0x09
		c.keys[8*BlockSize] ^= 0xE4
	}
	return c
}

// BlockSize returns the size of a block, 16 bytes.
func (c *Cipher) BlockSize() int { return BlockSize }

// Encrypt encrypts the first block of src into dst. dst and src can overlap
// entirely. This is AesEncryptBlock.
func (c *Cipher) Encrypt(dst, src []byte) {
	if len(src) < BlockSize || len(dst) < BlockSize {
		panic("rijndael: block is shorter than 16 bytes")
	}
	var s [BlockSize]byte
	copy(s[:], src)
	for r := 0; ; r++ {
		c.addRoundKey(&s, r)
		subBytes(&s, &sbox)
		shiftRows(&s)
		if r == c.rounds-1 {
			break
		}
		mixColumns(&s)
	}
	c.addRoundKey(&s, c.rounds)
	copy(dst, s[:])
}

// Decrypt decrypts the first block of src into dst. dst and src can overlap
// entirely. This is AesDecryptBlock.
func (c *Cipher) Decrypt(dst, src []byte) {
	if len(src) < BlockSize || len(dst) < BlockSize {
		panic("rijndael: block is shorter than 16 bytes")
	}
	var s [BlockSize]byte
	copy(s[:], src)
	c.addRoundKey(&s, c.rounds)
	for r := c.rounds - 1; ; r-- {
		shiftRowsR(&s)
		subBytes(&s, &sboxR)
		c.addRoundKey(&s, r)
		if r == 0 {
			break
		}
		mixColumnsR(&s)
	}
	copy(dst, s[:])
}

func (c *Cipher) addRoundKey(s *[BlockSize]byte, r int) {
	k := c.keys[r*BlockSize : (r+1)*BlockSize]
	for i := range s {
		s[i] ^= k[i]
	}
}

func subBytes(s *[BlockSize]byte, box *[256]byte) {
	for i, b := range s {
		s[i] = box[b]
	}
}

// shiftRows moves row r of the state r columns to the left. The state holds
// one column in each 4 bytes.
func shiftRows(s *[BlockSize]byte) {
	in := *s
	for i := range s {
		s[i] = in[(i+(i&3)<<2)&0xf]
	}
}

func shiftRowsR(s *[BlockSize]byte) {
	in := *s
	for i := range s {
		s[i] = in[(i-(i&3)<<2)&0xf]
	}
}

// mul multiplies a by b in the field of Rijndael.
func mul(a, b byte) byte {
	var p byte
	for b != 0 {
		if b&1 != 0 {
			p ^= a
		}
		hi := a & 0x80
		a <<= 1
		if hi != 0 {
			a ^= 0x1b
		}
		b >>= 1
	}
	return p
}

func mixColumns(s *[BlockSize]byte) {
	for c := 0; c < BlockSize; c += 4 {
		a0, a1, a2, a3 := s[c], s[c+1], s[c+2], s[c+3]
		s[c] = mul(a0, 2) ^ mul(a1, 3) ^ a2 ^ a3
		s[c+1] = a0 ^ mul(a1, 2) ^ mul(a2, 3) ^ a3
		s[c+2] = a0 ^ a1 ^ mul(a2, 2) ^ mul(a3, 3)
		s[c+3] = mul(a0, 3) ^ a1 ^ a2 ^ mul(a3, 2)
	}
}

func mixColumnsR(s *[BlockSize]byte) {
	for c := 0; c < BlockSize; c += 4 {
		a0, a1, a2, a3 := s[c], s[c+1], s[c+2], s[c+3]
		s[c] = mul(a0, 14) ^ mul(a1, 11) ^ mul(a2, 13) ^ mul(a3, 9)
		s[c+1] = mul(a0, 9) ^ mul(a1, 14) ^ mul(a2, 11) ^ mul(a3, 13)
		s[c+2] = mul(a0, 13) ^ mul(a1, 9) ^ mul(a2, 14) ^ mul(a3, 11)
		s[c+3] = mul(a0, 11) ^ mul(a1, 13) ^ mul(a2, 9) ^ mul(a3, 14)
	}
}
