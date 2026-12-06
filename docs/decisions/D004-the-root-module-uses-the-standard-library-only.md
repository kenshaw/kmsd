# D4. The root module uses the standard library only

Status: Decided. Amended by D19.

The root module, `github.com/kenshaw/kmsd`, has no `require` block. depguard
in `.golangci.yml` holds the rule.

The port needs AES, SHA-256, HMAC, binary encoding, TCP, structured logs and
an HTTP server for the operations port. The standard library has all of them.
The Prometheus text format is plain text, and kmsd writes it by hand (D11).

The `test` module has its own `go.mod`. It can require a third party package,
such as a container client for the cross tests of D13, after the maintainers
agree to that package.

D19 changes this decision. The commands under `cmd/` use `github.com/xo/ox`,
so the root module requires it. The library packages still import the
standard library and nothing else.
