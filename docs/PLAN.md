# kmsd Plan

This document records the plan for `github.com/kenshaw/kmsd`. Read it before
you change code here. The decisions are in [`decisions/`](decisions/README.md),
one file each. `AGENTS.md`, in the repository root, holds the rules for
writing code, and its table names every document and the task it is for.

## Purpose

kmsd is a Go port of vlmcsd, a KMS emulator in C that nobody maintains any
more (D1). It answers the activation requests of Windows and Office clients on
TCP port 1688. It runs as a container on Kubernetes (D3).

The port keeps the protocol and the policy of vlmcsd, byte for byte, and drops
what a container platform already does (D8). Where it differs from vlmcsd, a
decision says so (D17).

## How a request travels

A client opens TCP port 1688 and speaks connection oriented DCE/RPC:

1. The client sends a bind. It offers the KMS interface with the NDR32
   transfer syntax, the NDR64 transfer syntax and a BTFN entry.
2. The server answers with a bind ack that accepts one syntax and answers the
   BTFN entry. The client can send alter-context to change the contexts.
3. The client sends a request PDU with operation number 0. Its body holds one
   KMS request of version 4, 5 or 6.
4. The server decodes and checks the request, looks up the product, builds the
   response with the ePID, the HWID and the client count, encrypts it, and
   sends it in a response PDU.

The `rpc` package does steps 1, 2 and the framing of 3 and 4. The root
package `kmsd` does the KMS part of 3 and 4. The `server` package joins them
to a listener. D5 lists every package.

## Order of work

Each step ends in code that its own tests prove, and each runs the cross tests
of D13 that it can. Do not start a step before the one above it is done.

| Step | What | Done when |
| --- | --- | --- |
| M0 | The repository, the documents, the decisions, lint, CI and the agent skills | the tests in the root module pass. Done. |
| M1 | The oracle: a `test` module that builds vlmcsd and vlmcs at the reference commit, and a fixed clock and fixed randomness for them (D21) | a test runs the C client against the C server and passes, for V4, V5 and V6. Done. |
| M2 | `rijndael`: the cipher of V4 and the cipher of V6 (D6) | known answer vectors from the oracle pass, the 16 byte form matches `crypto/aes`, and a fuzz test round trips. Done. |
| M3 | The messages in `kmsd`: the V4, V5 and V6 request and response types, the encoding, the decoding, the encryption, the CBC-MAC and the HMAC | golden bytes from the oracle decode and encode back to the same bytes, for each version, from the side of the server and of the client. Done. |
| M4 | `kmd`: the reader of the product database and the embedded default (D16) | it reads the file of the reference commit, a fuzz test finds no panic, and every check of D16 has a test. Done. |
| M5 | The response policy in `kmsd`: the ePID and its randomization levels, the HWID, the client count (D9), the whitelisting and the check of the client time | a response built with a fixed clock and fixed randomness matches the golden bytes of the oracle. Done. |
| M6 | `rpc`: the PDUs, bind and alter-context, NDR32, NDR64, BTFN and faults (D7, D20) | golden binds and requests from the oracle round trip, the limits of D15 have tests, and a fuzz test finds no panic. Done. |
| M7 | `server`: the listener, the limits, the deadlines and the graceful shutdown | the C client activates against the Go server with every version, every transfer syntax, and BTFN on and off. Done. |
| M8 | `client` and `cmd/kmsc`, with the SRV lookup | the Go client activates against the C server in the same matrix as M7. Done. |
| M9 | `cmd/kmsd`: the flags, the environment, the INI file (D10) and the operations port (D11) | every INI key of vlmcsd is ported or refused with its decision, and the operations port has tests. Done. |
| M10 | The image and the manifests (D12), and CI for both | CI builds the image, runs the cross tests against it, and applies the manifests to a local cluster. Written, and run on a local kind cluster. CI on GitHub has not run yet. |

## What exists today

Every step from M0 to M10. The root module holds every package of D5, and
the `test` module holds the oracle and the cross tests. The Go server
answers every request of the golden files with the bytes of vlmcsd, the C
client activates against the Go server, and the Go client activates against
the C server, for each version, each transfer syntax and BTFN on and off.
[`PROGRESS.md`](PROGRESS.md) has the detail, and
[`BACKLOG.md`](BACKLOG.md) has what is left.

## Open questions

None is open. The maintainers answered O1 to O6 on 2026-12-06:

| Question | Answer | Where it is recorded |
| --- | --- | --- |
| O1. Can kmsd port the C code line by line, and copy `vlmcsd.kmd` and the tables of `kmsdata.c`? | yes | D18 |
| O2. Are the binaries `kmsd` and `kmsc`? | yes | D5 |
| O3. Which flag library do the commands use? | `github.com/xo/ox` | D19 |
| O4. Does the module path stay `github.com/kenshaw/kmsd`? | yes | D2 |
| O5. Where does the image go, and does CI publish it? | `docker.io/kenshaw/kmsd`, and CI builds and publishes it | D12 |
| O6. Does the image hold the client binary too? | yes | D12 |

A new question goes here with the next number. Do not answer one yourself.
Ask the maintainers, and record the answer as a decision.
