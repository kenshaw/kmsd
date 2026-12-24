# Progress

This file records where the work stands, so that a session that ends or
crashes can resume. Update it when a piece of work starts or ends. Work that is
known and not done goes in [`BACKLOG.md`](BACKLOG.md), and a decision goes in
[`decisions/`](decisions/README.md).

## Where the work stands

Every step of [`PLAN.md`](PLAN.md), M0 to M10, is written and tested on
2026-12-06. All of it is committed and pushed to GitHub.

On 2026-12-06 the maintainers accepted the plan, which made D1 to D17
Decided, and answered the open questions O1 to O6. D18 and D19 record the
answers that needed a decision of their own. The work then wrote D20 to D23:

- D20 corrects D7. vlmcsd does not reassemble fragments, so kmsd does not.
- D21 builds the oracle on the host, with a library that fixes the clock and
  `rand`, and with locals of C that start at zero.
- D22 names the settings, and moves the port flag to `--listen-port`,
  because Kubernetes sets `KMSD_PORT` for a Service named kmsd.
- D23 lists the small differences from vlmcsd, none of which changes the
  bytes on the wire.

What the tests prove:

- The ciphers give the known answers of `crypto.c`, the 16 byte form is
  AES, and the CMAC and the CBC mode match the oracle.
- For every scenario in `testdata/oracle`, the Go policy writes the response
  bytes of vlmcsd, the Go RPC server writes its PDUs, and the Go client
  writes the PDUs of vlmcs. The scenarios cover V4, V5 and V6, NDR32 and
  NDR64, BTFN on and off on each side, alter-context, a refusal by the white
  list, an unsupported version, and random ePIDs at start and in each
  response.
- vlmcs activates against the Go server, and the Go client activates against
  vlmcsd, in all 48 combinations of version, transfer syntax and BTFN on each
  side. vlmcs fails on any difference from Microsoft RPC.
- A fuzz test of each parser finds no panic: the KMS requests and responses,
  the RPC server and client, the product database and the INI file.
- The image builds, runs as a user that is not root with a read only root,
  and activates. On a local kind cluster, the manifests roll out two ready
  replicas, and kmsc activates against the Service from a Pod.
- The workflows Test and Image pass on GitHub. Image tests the image, rolls
  it out on kind, activates from a Pod, and publishes the tag `edge` of
  `docker.io/kenshaw/kmsd` for amd64 and arm64.

- On 2026-12-23, real clients activated against the published image. kmsd
  ran as an Incus container from `docker.io/kenshaw/kmsd:edge`. A Windows 11
  Pro VM, build 26300, set its KMS host to that container with `slmgr /skms`.
  Windows activated with the public volume key of Pro, and so did Office LTSC
  Professional Plus 2024 with `ospp.vbs`. Both report 180 days of activation,
  and kmsd logged each request as a V6 request with the result ok.
- On 2026-12-23, D24 added Office 2021 and Office 2024 to the embedded
  database. The same Office LTSC Professional Plus 2024 activated against a
  build with the new database, and kmsd logged the product as Office 2024 in
  place of unknown. The C oracle reads the new database, and the recordings
  `v6-office2021` and `v6-office2024` show that vlmcsd gives the same answer.
- On 2026-12-24, D25 added Windows Server 2022, Windows Server 2025, Windows
  11 SE and the KMS ID of Enterprise multi-session to the embedded database.
  The recordings `v6-ws2022` and `v6-ws2025` show that vlmcsd gives the same
  answer. A Windows Server 2025 Standard VM, changed from the evaluation
  edition with the public volume key, activated against a build with the new
  database. It reports 180 days of activation, and kmsd logged the product as
  Windows Server 2025.

What is not proven: a client of KMS V4 or V5, such as Windows Vista or
Office 2010, has not activated against kmsd. The tests prove those versions
against vlmcs only.

## How the plan was made

The plan came from a reading of the C source at the reference commit and a
review by two other models on 2026-12-04. Gemini 3.1 Pro answered eight
questions about the port. GPT-6 Astra reviewed the draft plan point by point.
DeepSeek was asked and did not answer, because the account had no balance.
Where a model was wrong about the C source, the decision says so, as D6 does
for the key length of V4.
