# D6. V4 and V6 use a hand written Rijndael, and V5 uses crypto/aes

Status: Decided.

`crypto.c` at the reference commit uses three ciphers:

- V4 hashes the request with a CBC-MAC. It pads with 0x80, starts from a zero
  block, and uses Rijndael with a 20 byte key, which is 160 bits, and 11
  rounds. `crypto/aes` takes a key of 16, 24 or 32 bytes only.
- V5 encrypts with standard AES-128 in CBC mode. `crypto/aes` and
  `crypto/cipher` do this.
- V6 encrypts with AES-128 in CBC mode, but after the key expansion it changes
  three bytes: byte 0 of round key 4 is XOR 0x73, byte 0 of round key 6 is XOR
  0x09, and byte 0 of round key 8 is XOR 0xE4. `crypto/aes` does not expose
  its round keys, so V6 cannot use it. V6 adds an HMAC-SHA256, and
  `crypto/sha256` and `crypto/hmac` do that.

The `rijndael` package implements one Rijndael cipher with a key length of 16
or 20 bytes and an option for the V6 change. It encrypts and decrypts.

Three kinds of test hold it. Known answer vectors come from the C code (D13).
A test runs `rijndael` with a 16 byte key and no V6 change against
`crypto/aes`, which proves that the shared part is standard AES. A fuzz test
checks that decryption reverses encryption.

The keys are public constants, so a timing side channel reveals nothing. The
cipher can use lookup tables, and it does not have to run in constant time.

Gemini said that V4 uses a 16 byte key. That is wrong: `crypto.h` defines
`V4_KEY_BYTES` as 20, and `AesInitKey` derives 11 rounds from it.

The SHA-256 and HMAC of `crypto_internal.c`, and the choice of OpenSSL or the
Windows library in `crypto_openssl.c` and `crypto_windows.c`, are not ported.
The standard library replaces them.
