# kmsd

kmsd is a Go port of vlmcsd, a KMS emulator in C that nobody maintains any
more. KMS, the Key Management Service, is the protocol that Windows and Office
use to activate a volume licensed copy. kmsd runs as a container on
Kubernetes. See D1 and D3.

## Standing rules

These hold in every `xo` style repository, for every coding agent.

1. Stage changes for review. Commit and push only when a maintainer says so.
2. Load the `simple-english` skill before you write any text that a person
   reads: a document, a code comment, an error message or a commit message.
   Follow it for that text.
3. Load the `go-pedantry` skill before you write or review Go code. Follow it
   where it does not conflict with a rule in this file. A rule here wins.

`CLAUDE.md` holds one line that imports this file, so that Claude Code and
every other agent read the same rules. Edit this file, not that one.

## Which document to read

Read `docs/PLAN.md` first. It holds the order of work and the open questions.
`docs/decisions/` holds every decision, one file each, and
`docs/decisions/README.md` is a table of all 23. Read the status of a
decision, because a Proposed one can still change. Do not decide an open
question on your own. Ask the maintainers.

Then by what you are doing:

| If you are | Read |
| --- | --- |
| starting a step of the plan | `docs/PLAN.md`, then `docs/PROGRESS.md` for where the last session stopped |
| porting a C file | `docs/UPSTREAM.md`, which says where the source is and which package takes each file |
| writing the cipher | D6 |
| writing the RPC layer | D7 and D15 |
| writing a parser of input from the network or a file | D15. It needs a fuzz test |
| writing a test that compares with vlmcsd | D13 and D21 |
| reading the clock or making random bytes | D14 |
| writing a setting, a flag or an INI key | D10 and D22, then D8 for what is dropped |
| writing logs, metrics or probes | D11 |
| changing the image or the manifests | D12, then `docs/DEPLOY.md` |
| deploying kmsd, or helping a person deploy it | `docs/DEPLOY.md` |
| making kmsd behave differently from vlmcsd | D17 and D23. Write the decision first |
| asking why something is the way it is | the index in `docs/decisions/README.md` |
| looking for work that is known and not done | `docs/BACKLOG.md` |
| resuming a session that ended or crashed | `docs/PROGRESS.md` |
| answering a lint finding | the rule below, under Linting |
| writing a document, a comment, an error message or a commit message | the `simple-english` skill, then Writing documentation below |
| adding or updating an agent skill | `CONTRIBUTING.md`, under Agent skills |

`CONTRIBUTING.md` is the same thing for a person, and shorter.

A document that is not in that table does not exist. If you cannot find where
something is written down, it is not written down, and it is an open question.

## Hard rules

1. The library packages import the standard library and nothing else. The
   packages under `cmd/` can also import `github.com/xo/ox`, which is the
   one requirement of the root module. depguard holds both rules. Any other
   third party package goes in the `test` module, and only after the
   maintainers agree to it. See D4 and D19.
2. vlmcsd at the commit of D1 is the specification. Read it in `upstream/`,
   as `docs/UPSTREAM.md` says. Where the Go code and the C code disagree on
   the wire, the C code is right, unless a decision records the difference
   (D17).
3. A file, a table or a key that you copy from the C source says where it
   came from: the C file and the name of the table or the constant in it.
   See D18.
4. A golden file holds bytes that the C oracle wrote, never bytes that the Go
   code wrote. A test that compares the Go code with its own output proves
   nothing. See D13.
5. Never call `time.Now` and never read `crypto/rand` in the protocol code.
   Take a clock and a source of randomness as fields, and read the real ones
   only in a file named `defaults.go`. forbidigo holds that. See D14.
6. Do not make the ciphers of V4 and V6 into standard AES. They differ from
   it on purpose, and the known answer vectors from the oracle hold them. See
   D6.
7. Every parser of input from the network or a file checks each length
   against the bytes that are left before it allocates, and has a fuzz test.
   No input can make kmsd panic. See D15.
8. There is no mutable package state: no registry, no global configuration,
   no `init` function. A value carries its configuration. gochecknoinits
   holds the last part.
9. The process runs in the foreground, logs JSON to standard error, and never
   forks, never writes a pid file and never changes its user. Kubernetes does
   those jobs. See D8.
10. The root module builds with `CGO_ENABLED=0` and for 32 bit targets. CI
    checks both. The C oracle lives in the `test` module and is the only C
    here.

## Layout

D5 holds the packages and the C files that each one ports. In short:

- `/` is the package `kmsd`: the KMS messages of V4, V5 and V6 and the
  response policy. It is the library API.
- `rijndael/` holds the two block ciphers that are not standard AES.
- `kmd/` reads the product database and embeds the default one.
- `rpc/` holds the subset of DCE/RPC that KMS uses.
- `server/` and `client/` join the two layers to a listener and a dialer.
- `cmd/kmsd` and `cmd/kmsc` are the binaries.
- `deploy/` holds the Containerfile and the Kustomize base.
- `internal/oracle` reads the golden files of `testdata/oracle` for the
  tests of every package.
- `test/` is a separate module with its own `go.mod`. It holds the C oracle
  and the cross tests.

Every package of D5 exists. A new package needs a decision first.

## Go conventions

Wrap every error with `%w`, never `%s` or `%v`:

```go
if err != nil {
	return nil, fmt.Errorf("reading the bind of %s: %w", addr, err)
}
```

Write an error message in lower case, starting with a gerund. Do not write
"failed to" or "error". Name what failed.

Declare a sentinel error as a constant of the type `Error` in `error.go`,
never as a variable. A variable from `errors.New` can be changed by any
importer, and a constant cannot. Keep the `Err` prefix. Compare with
`errors.Is`.

Accept interfaces and return concrete structs. Keep an interface to three
methods or fewer, and define it where it is used.

Put `context.Context` first in every parameter list and name it `ctx`. Never
store it in a struct.

Name a package with one short lower case word that is not the name of a
standard library package. Do not stutter: write `rpc.Bind`, not
`rpc.RPCBind`.

Name a receiver with one or two lower case letters, the same on every method
of the type. Never write `this` or `self`.

Write a wire format with `encoding/binary` and explicit offsets. Never cast
bytes to a struct with `unsafe`, and never trust the layout of a Go struct to
match the wire.

Name a constant for each offset, size and value that the C source names, with
the C name in its comment, so that a reader can find it in `upstream/`.

## Linting

`.golangci.yml` holds the rules. The posture is `default: all` with a disable
list, and every disabled linter has its reason beside it.

```bash
golangci-lint run ./...
```

### The rule for a lint finding

A linter that makes idiomatic Go worse is disabled, with the reason written
beside it in the configuration. Only a real defect gets a code change. Ask
which one it is before you touch the code. If the remedy reads worse than
what it replaces, that is the answer.

A change made to quiet a linter, rather than to fix something, is itself a
defect. Never write `defer func() { _ = conn.Close() }()`. Write
`defer conn.Close()`, and add the function to the `errcheck` exclusions with
the reason. Never add an empty `case` to satisfy a linter. A guard that can
never fire is not a fix.

## Before you commit

Run these:

```bash
gofmt -l . && go vet ./... && go build ./... && go test -race -count=2 ./...
golangci-lint run ./...
CGO_ENABLED=0 go build ./... && GOARCH=386 go vet ./... && GOARCH=arm go vet ./...
```

`gofmt -l .` must print nothing. Run the tests with `-count=2`, because that
is what CI runs.

`./...` does not reach the `test` module, because it has its own `go.mod`.
Run its tests from inside it. They need the C source in `upstream/`, as
`docs/UPSTREAM.md` says, and a C compiler, and they skip without the source:

```bash
cd test && go test -race -count=2 ./... && golangci-lint run ./...
```

When a change of the oracle changes what the C programs write, write the
golden files again from inside `test`, and read the difference before you
commit it:

```bash
go test -run TestTheGoldenFilesAreCurrent -update .
```

## Writing documentation

A new document goes in `docs/`. Only `README.md`, `AGENTS.md`, `CLAUDE.md` and
`CONTRIBUTING.md` belong in the repository root, and
`TestTheRootHoldsFourDocuments` holds that. Add a new document to the table at
the top of this file and to the one in `README.md`.
`TestEveryDocumentIsInBothTables` fails when you do not.

A decision goes in a file of its own in `docs/decisions/` and nowhere else.
Name it `D<nnn>-<title>.md` with the next number. It opens with
`# D<n>. <title>`, a blank line, and `Status: <status>.`, where the status is
`Decided`, `Proposed`, `Amends D<n>` or `Superseded by D<n>`. Add its row to
`docs/decisions/README.md`. `TestTheDecisionIndexIsComplete` prints the row
when it is missing. If your decision changes an earlier one, say so in both
statuses. `TestAnAmendmentPointsBothWays` holds that.

Never name a person in a document, a comment, an error message or a commit
message, and never write as if one person owns the project. More than one
maintainer works here. Write "the maintainers" for whoever decides, and write
"you" only for the reader who follows a step. The copyright line in `LICENSE`
and the module path are the only places that hold a name.
`TestNoDocumentNamesAPerson` holds that.

Write plain English. Use short sentences and the active voice. Use `can`,
`will` and `must`. Do not use semicolons or dashes as punctuation. Put the
condition before the command.

`TestProseIsSimpleEnglish` checks the rules of the `simple-english` skill that
a machine can check, in every document, every comment and every error and test
message. It skips text in backticks or double quotes. If it reports a
sentence, rewrite the sentence.

Work that is known and not done goes in `docs/BACKLOG.md`. When an item is
done, delete it, and record anything decided in `docs/decisions/`. Update
`docs/PROGRESS.md` when a step starts or ends.
