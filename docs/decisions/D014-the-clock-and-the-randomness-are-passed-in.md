# D14. The clock and the randomness are passed in

Status: Decided.

The protocol code never calls `time.Now` and never reads `crypto/rand`
itself. A server or a client takes a clock, a `func() time.Time`, and a source
of randomness, an `io.Reader`, as fields of its value. When a field is nil,
the code uses `time.Now` or `crypto/rand.Reader`. A golden test sets both.

There is no package variable to replace. Two tests that replace one package
variable at the same time interfere, and a test that runs in parallel cannot
own it.

Only a file named `defaults.go` reads the real clock or the real randomness,
and forbidigo in `.golangci.yml` holds that rule.
