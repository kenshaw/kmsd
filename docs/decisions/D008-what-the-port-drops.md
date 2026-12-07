# D8. What the port drops

Status: Decided.

Kubernetes starts the process, restarts it, gives it a user and a network, and
collects its output. These parts of vlmcsd do those jobs on a host that has no
supervisor, or exist for a platform that Go already covers. The port drops
them.

| Feature of vlmcsd | Where | What replaces it |
| --- | --- | --- |
| the Windows service | `ntservice.c` | the Deployment |
| the TAP adapter for a VPN on Windows | `wintap.c` | nothing, the Pod has a network |
| a process per connection, with the client lists in shared memory | `vlmcsd.c`, `kms.c` | a goroutine per connection, and no client list (D9) |
| inetd mode | `vlmcsd.c` | nothing |
| setuid and setgid | `vlmcsd.c` | `runAsNonRoot` and `runAsUser` in the security context |
| the pid file and the daemon mode | `vlmcsd.c` | nothing, the process runs in the foreground |
| the log file | `output.c` | `log/slog` on standard error, which the runtime collects |
| the multi call binary | `vlmcsdmulti.c` | two binaries (D5) |
| the DNS resolver | `dns_srv.c`, `ns_name.c`, `ns_parse.c` | `net.Resolver.LookupSRV`, with priority and weight |
| the library | `libkms.c` | the root package |
| the code for Android, musl, MinGW and Cygwin | `getifaddrs-musl.c`, `ifaddrs-android.c`, the `_mingw_gcc.c` files | the Go toolchain |
| the choice of crypto library | `crypto_openssl.c`, `crypto_windows.c`, `crypto_internal.c` | the standard library (D6) |

A flag or an INI key of vlmcsd for a dropped feature is an error that names
the key and this decision (D10). kmsd does not ignore it. D22 lists those
keys, and the flags of vlmcs that kmsc drops.
