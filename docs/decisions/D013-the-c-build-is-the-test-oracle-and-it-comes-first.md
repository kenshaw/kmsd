# D13. The C build is the test oracle, and it comes first

Status: Decided. Amended by D21.

An oracle is the program whose answers count as right. CI cannot run a
Windows client, so the oracle is vlmcsd itself, built from the commit that D1
names, in a container that the `test` module builds.

The tests:

- Cross tests run the C client `vlmcs` against the Go server, and the Go
  client against the C server `vlmcsd`. They cover each protocol version,
  each transfer syntax, a bind with and without BTFN, alter-context and a
  fragmented request.
- Golden files hold request and response bytes that the C programs wrote with
  a fixed clock and fixed randomness. The Go code must write the same bytes.
  A golden file that the Go code wrote proves nothing, so no golden file comes
  from the Go code.
- Known answer vectors for both ciphers of D6 come from a small C program,
  built against `crypto.c` in the same container.
- Every parser of input from the network or from a file has a fuzz test.

The oracle comes before the first Go package, and each step of the plan runs
the cross tests that it can. The first draft of the plan put the cross tests
last. OpenAI said that this finds a wrong wire format after everything
depends on it, and that is right.

D21 says how the oracle is built and how the C programs get a fixed clock
and fixed randomness. It runs on the host and not in a container.
