# Upstream

vlmcsd is the specification. This document says where to read it and which
package here ports each of its files. D1 names the reference commit.

## Fetch the source

The C source is not in this repository. Clone it into `upstream/`, which the
root `.gitignore` ignores:

```bash
git clone https://github.com/Wind4/vlmcsd.git upstream
git -C upstream checkout 70e03572b254688b8c3557f898e7ebd765d29ae1
```

kmsd can copy from it (D18). A copied file, table or key says which C file
and which name it came from.

Read the C at that commit, and at no other. A fork of vlmcsd can differ, and a
difference that came from a fork is a difference from the reference (D17).

The manual pages in `upstream/man` describe the flags and the INI keys:
`vlmcsd.8` for the server, `vlmcs.1` for the client, `vlmcsd.ini.5` for the
INI file and `vlmcsd.7` for KMS in general.

## Where each file goes

| C file | Package here | What it holds |
| --- | --- | --- |
| `kms.c`, `kms.h` | `kmsd` | the V4, V5 and V6 messages, the ePID, the HWID and the client count |
| `crypto.c`, `crypto.h` | `rijndael`, `kmsd` | the block cipher goes to `rijndael`, and the modes, the CBC-MAC of V4 and the HMAC of V6 go to `kmsd` (D6) |
| `kmsdata.c`, `kmsdata-full.c`, `etc/vlmcsd.kmd` | `kmd` | the product database (D16) |
| `rpc.c`, `rpc.h`, `msrpc-server.c`, `msrpc-client.c` | `rpc` | DCE/RPC (D7) |
| `network.c` | `server`, `client` | the listener and the dialer |
| `vlmcsd.c` | `server`, `cmd/kmsd` | the daemon, its flags and its INI file (D10) |
| `vlmcs.c` | `client`, `cmd/kmsc` | the client and its flags |
| `output.c` | `cmd/kmsd`, `cmd/kmsc` | the log lines and the printed results |
| `helpers.c`, `endian.c`, `endian.h`, `types.h` | wherever each helper is used | parsing of arguments, GUIDs and byte order |
| `shared_globals.c`, `shared_globals.h`, `config.h` | nothing | the globals and the build switches become fields and configuration |
| `dns_srv.c`, `ns_name.c`, `ns_parse.c`, `resolv.h`, `nameser.h` | `client` | replaced by `net.Resolver.LookupSRV` (D8) |
| `crypto_internal.c`, `crypto_openssl.c`, `crypto_windows.c` | nothing | replaced by the standard library (D6) |
| `ntservice.c`, `wintap.c`, `libkms.c`, `vlmcsdmulti.c` | nothing | dropped (D8) |
| `getifaddrs-musl.c`, `ifaddrs-android.c`, the `_mingw_gcc.c` files, `wingetopt.c` | nothing | dropped (D8) |

## The compile time switches

vlmcsd builds with many `NO_` switches in `config.h`, such as
`NO_CLIENT_LIST`, `NO_STRICT_MODES` and `NO_LOG`. Read the code as if every
switch is off, which is the full build. A behavior that a switch removes is
still a behavior of the reference.
