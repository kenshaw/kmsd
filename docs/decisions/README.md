# Decisions

Every decision this project made is a file in this folder, one per decision,
named by its number and its title. This table is the index. Find the number
here, then open the file.

Each file opens with its status. "Decided" means the maintainers chose it.
"Proposed" means an agent or a peer model suggested it and a maintainer did
not confirm it yet. A decision that changes an earlier one says so in its
status, as "Amends" and the number, and the earlier one says it back, as
"Amended by" and the number.
Read the status before the decision.

A new decision gets the next number and a file of its own. Add its row here.
`TestTheDecisionIndexIsComplete` fails when a decision has no row or a row is
wrong, and it prints the row to add.

| # | Decision | Status |
| --- | --- | --- |
| [D1](D001-kmsd-is-a-go-port-of-vlmcsd.md) | kmsd is a Go port of vlmcsd | Decided |
| [D2](D002-the-repository-follows-the-layout-of-the-xo-projects.md) | The repository follows the layout of the xo projects | Decided |
| [D3](D003-the-target-is-a-container-on-kubernetes.md) | The target is a container on Kubernetes | Decided |
| [D4](D004-the-root-module-uses-the-standard-library-only.md) | The root module uses the standard library only | Decided. Amended by D19 |
| [D5](D005-the-packages.md) | The packages | Decided |
| [D6](D006-v4-and-v6-use-a-hand-written-rijndael.md) | V4 and V6 use a hand written Rijndael, and V5 uses crypto/aes | Decided |
| [D7](D007-the-rpc-layer-keeps-ndr64-btfn-alter-context-and-fragments.md) | The RPC layer keeps NDR64, BTFN, alter-context and fragments | Decided. Amended by D20 |
| [D8](D008-what-the-port-drops.md) | What the port drops | Decided |
| [D9](D009-replicas-are-stateless.md) | Replicas are stateless | Decided |
| [D10](D010-configuration-comes-from-flags-the-environment-and-an-ini-file.md) | Configuration comes from flags, the environment and an INI file | Decided. Amended by D22 |
| [D11](D011-a-second-port-serves-health-readiness-and-metrics.md) | A second port serves health, readiness and metrics | Decided |
| [D12](D012-the-image-is-static-and-the-manifests-are-a-kustomize-base.md) | The image is static, and the manifests are a Kustomize base | Decided |
| [D13](D013-the-c-build-is-the-test-oracle-and-it-comes-first.md) | The C build is the test oracle, and it comes first | Decided. Amended by D21 |
| [D14](D014-the-clock-and-the-randomness-are-passed-in.md) | The clock and the randomness are passed in | Decided |
| [D15](D015-every-input-has-a-limit.md) | Every input has a limit | Decided |
| [D16](D016-the-product-database-is-the-kmd-format-embedded.md) | The product database is the kmd format, embedded | Decided. Amended by D24 and D25 |
| [D17](D017-every-difference-from-vlmcsd-is-a-decision.md) | Every difference from vlmcsd is a decision | Decided |
| [D18](D018-kmsd-can-copy-the-code-and-the-data-of-vlmcsd.md) | kmsd can copy the code and the data of vlmcsd | Decided |
| [D19](D019-the-commands-use-xo-ox.md) | The commands use xo/ox | Amends D4 |
| [D20](D020-the-rpc-layer-does-not-reassemble-fragments.md) | The RPC layer does not reassemble fragments | Amends D7 |
| [D21](D021-the-oracle-builds-with-the-host-compiler-and-a-fixed-clock.md) | The oracle builds with the host compiler and a fixed clock | Amends D13 |
| [D22](D022-the-settings-of-kmsd.md) | The settings of kmsd | Amends D10 |
| [D23](D023-the-small-differences-from-vlmcsd.md) | The small differences from vlmcsd | Decided |
| [D24](D024-the-database-adds-office-2021-and-2024.md) | The database adds Office 2021 and Office 2024 | Amends D16 |
| [D25](D025-the-database-adds-windows-server-2022-and-2025.md) | The database adds Windows Server 2022 and Windows Server 2025 | Amends D16 |
