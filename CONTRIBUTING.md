# Contributing to kmsd

Read three things before you change anything.

[`docs/PLAN.md`](docs/PLAN.md) holds the order of work and the open
questions. Do not answer an open question on your own. Ask the maintainers.

[`AGENTS.md`](AGENTS.md) holds the rules: 10 of them, plus the Go conventions,
the lint policy and the commands to run. It is written for a coding agent, and
everything in it applies to a person. `CLAUDE.md` holds one line that imports
it, for Claude Code.

[`docs/decisions/`](docs/decisions/README.md) holds every decision, one file
each, with the reason and what was rejected. The index lists all 25 with their
status.

## Before you send a change

```bash
gofmt -l . && go vet ./... && go build ./... && go test -race -count=2 ./...
golangci-lint run ./...
```

`gofmt -l .` must print nothing.

The cross tests against vlmcsd are in the `test` module. They need the C
source in `upstream/` and a C compiler. Run them from inside `test`:

```bash
cd test && go test -race -count=2 ./...
```

## Read the C source

vlmcsd is the specification. [`docs/UPSTREAM.md`](docs/UPSTREAM.md) says how
to fetch it at the reference commit and which package ports each of its
files.

## Agent skills

The repository carries two agent skills. A skill is a set of instructions that
a coding agent loads for a task. `simple-english` sets how prose is written,
and `go-pedantry` sets how Go is written. They are the same skills that
`github.com/xo/dbmeta` carries.

`skills-lock.json` names the source of each skill. The `skills` command from
npm writes that file. It writes each skill into two folders: Codex and the
other agents read `.agents/skills/<name>`, and Claude Code reads
`.claude/skills/<name>`.

To add a skill or to update one, run this in the repository root. The example
updates `simple-english`:

```bash
npx skills@1.7.0 add AminBlg/SimpleEnglish --skill simple-english --agent codex claude-code --copy -y
```

Keep `--copy`. Without it, the command writes `.claude/skills/<name>` as a
symbolic link. A Windows checkout writes a symbolic link as a text file, and
Claude Code then loads no skill and says nothing. `TestSkillsAreCopies` fails
on a link, and it fails when the two folders differ.

`.claude/settings.local.json` holds the Claude Code permissions of one person.
The root `.gitignore` ignores it.
