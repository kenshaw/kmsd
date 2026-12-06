# D5. The packages

Status: Decided.

| Package | Holds | Ported from |
| --- | --- | --- |
| `kmsd`, the root | the KMS messages of protocol versions 4, 5 and 6: the types, the encoding and decoding, the encryption, and the response policy, which is the ePID, the HWID and the client count | `kms.c`, `kms.h`, `crypto.c` without the block cipher |
| `rijndael` | the two block ciphers that are not standard AES: a 160 bit key for V4, and a changed key schedule for V6 (D6) | `crypto.c` |
| `kmd` | the reader of the product database format, and the default database, embedded (D16) | `kmsdata.c`, `etc/vlmcsd.kmd` |
| `rpc` | the subset of connection oriented DCE/RPC that KMS uses: the PDUs, the bind negotiation, NDR32, NDR64, BTFN and fragments (D7) | `rpc.c`, `rpc.h`, `msrpc-server.c`, `msrpc-client.c` |
| `server` | the TCP listener, the limits of D15, the deadlines and the graceful shutdown | `network.c`, `vlmcsd.c` |
| `client` | a KMS client that sends one activation request and checks the response | `vlmcs.c`, `dns_srv.c` |
| `cmd/kmsd` | the server binary: the configuration of D10 and the operations port of D11 | `vlmcsd.c`, `output.c` |
| `cmd/kmsc` | the client binary, to test a server | `vlmcs.c` |

A PDU is one protocol data unit, the message that DCE/RPC sends. The
maintainers chose the names `kmsd` for the server and `kmsc` for the client,
which answers open question O2. The C names are `vlmcsd` and `vlmcs`.

The root package holds the messages because they are the API. A program that
answers KMS inside another server imports `kmsd` and `rpc`, and nothing else.

The name of a package is one short word, and it is never the name of a
standard library package. That is why the block cipher is `rijndael` and not
`aes` or `crypto`.

Gemini proposed a `crypto` package and a `data` package. The first hides the
standard library package of the same name, and the second names nothing.
