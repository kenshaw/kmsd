# D22. The settings of kmsd

Status: Amends D10.

D10 set the order of the settings: a flag, then the environment variable
`KMSD_` and the name of the flag, then the INI file, then the default. This
decision names the settings and adds what M9 and M10 found.

The flags of `kmsd` have long names, and a short name where vlmcsd has a
letter for the same setting, such as `-L` for `--listen` and `-r` for
`--randomization-level`. vlmcsd writes a switch as `-N0` or `-N1`, and kmsd
writes `--ndr64=false` or `--ndr64`. Its flag `-v` shows the version, as ox
does, and `--verbose` logs at the debug level.

The default port of an address is `--listen-port`, not `--port`. Kubernetes
sets the variable `KMSD_PORT` to a URL in every Pod of the namespace of a
Service named `kmsd`, and kmsd then read that URL as its port and failed to
start. A cluster test found it. The Deployment also sets
`enableServiceLinks` to false, so that no variable of a Service reaches
kmsd.

The INI file keeps the keys of `vlmcsd.ini`. vlmcsd matches a key by its
prefix in any case, so `Listenfoo` counts as `Listen`. kmsd matches the
whole key in any case, so a key with a typing error fails at start, as D10
wants. A key that is neither a setting nor the INI name of a CSVLK is an
error.

These keys of vlmcsd are refused, with the reason in the error:
`MaintainClients` and `StartEmpty` (D9), `VPN`, `FreeBind`, `PIDFile`,
`LogFile`, `LogDateAndTime`, `user`, `group` and `ExitLevel` (D8). Bit 1 of
`PublicIPProtectionLevel` listens on the private addresses of the host only,
and a Pod listens on the addresses of its Service, so kmsd refuses it. Bit 2,
which closes a connection from a public address, is ported.

kmsd adds four settings that vlmcsd does not have:

| Setting | Default | Why |
| --- | --- | --- |
| `--ops-listen` | `:9688` | the operations port of D11 |
| `--drain-timeout` | `10s` | the time a shutdown waits for open connections (D11) |
| `--max-conns-per-ip` | `0`, no limit | the limit for one address of D15. vlmcsd has none, so the default keeps its behavior |
| `--ini` | none | the INI file, the `-i` of vlmcsd, which `KMSD_INI` can name too |

The list settings, `--listen` and `--epid`, take a list in one environment
variable with commas between the values, because a variable holds one
string.

`kmsc` takes the flags of vlmcs that test a server, with the same letters.
It drops `-G`, which writes a file of ePIDs from a server, `-d`, `-i`, `-P`
and `-e`, because they serve a person at a terminal and not a test of a
server.
