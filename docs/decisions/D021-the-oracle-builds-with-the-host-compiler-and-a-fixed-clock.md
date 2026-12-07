# D21. The oracle builds with the host compiler and a fixed clock

Status: Amends D13.

D13 put the C oracle in a container. It runs on the host instead. The `test`
module copies `upstream/` to a temporary directory and builds `vlmcsd` and
`vlmcs` there with `make` and the C compiler of the host. A GitHub runner has
both, and a container adds a runtime to CI and to each laptop for no gain.

The C programs read the clock with `time` and `gettimeofday`, and they make
random numbers with `rand`. A small library, `test/oracle/csrc/fixed.c`,
replaces those four functions, and the oracle loads it with `LD_PRELOAD`.
`KMSD_ORACLE_TIME` sets the time, and `KMSD_ORACLE_RAND` sets the one value
that every call of `rand` returns. A constant value matters because the
`rand32` macro of `types.h` calls `rand` more than once in one expression,
and C does not fix the order of those calls. With one value, the order does
not change the result. With the `RAND_MAX` of glibc, `rand32` is
`(rand() << 1) | (rand() & 1)`. The server and the client get different values, so that
the IV of a request and of a response differ, which vlmcs checks.

vlmcs sends the bytes after the workstation name from a buffer that it never
clears, and vlmcsd leaves pad bytes of the bind ack and of a fault the same
way. The oracle builds with `-ftrivial-auto-var-init=zero`, so those bytes
are zero on every run. kmsd writes zero there too. That is not a difference
from vlmcsd under D17, because vlmcsd does not decide those bytes.

The golden files are in `testdata/oracle` in the root module, so that the
unit tests of every package can read them. `TestTheGoldenFilesAreCurrent`
records each scenario again and fails when a file differs. With `-update` it
writes the files. The server records with `-r0`, so that its ePIDs are the
defaults of the product database and not random ones.

The known answer vectors come from `test/oracle/csrc/kat.c`, which links
`crypto.c` of the reference commit and prints the vectors of the three
ciphers, the CBC-MAC of V4 and the CBC mode with its padding.
