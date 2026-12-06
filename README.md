# kmsd

kmsd is a KMS server written in Go. KMS, the Key Management Service, is the
protocol that Windows and Office use to activate a volume licensed copy
against a server on the local network. kmsd is a port of
[vlmcsd](https://github.com/Wind4/vlmcsd), which is written in C and has no
commit after July 2023.

kmsd runs as a container on Kubernetes. It answers on TCP port 1688, and it
serves health, readiness and metrics on a second port.

Use kmsd only for copies that your organization licensed for volume
activation.

## Status

No code of the port exists yet. The plan, the decisions and the order of work
are written. [`docs/PLAN.md`](docs/PLAN.md)
holds the plan, and [`docs/PROGRESS.md`](docs/PROGRESS.md) says where the work
stands.

## Documents

| Document | What it holds |
| --- | --- |
| [`docs/PLAN.md`](docs/PLAN.md) | the purpose, the order of work and the open questions |
| [`docs/PROGRESS.md`](docs/PROGRESS.md) | where the work stands |
| [`docs/BACKLOG.md`](docs/BACKLOG.md) | work that is known and not done |
| [`docs/UPSTREAM.md`](docs/UPSTREAM.md) | where to read vlmcsd and which package ports each file |
| [`docs/decisions/`](docs/decisions/README.md) | every decision, one file each |
| [`AGENTS.md`](AGENTS.md) | the rules for writing code here |
| [`CONTRIBUTING.md`](CONTRIBUTING.md) | how to send a change |

## License

The code here is under the MIT license, in [`LICENSE`](LICENSE). kmsd ports
the code of vlmcsd and embeds its product database, which the maintainers
decided in D18. The vlmcsd repository has no license file.
