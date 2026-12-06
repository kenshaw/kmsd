# D2. The repository follows the layout of the xo projects

Status: Decided.

The maintainers asked for the layout of the `github.com/xo` projects, with
`github.com/xo/dbmeta` as the model. That brings these parts:

- `AGENTS.md` holds the rules for a coding agent, and `CLAUDE.md` holds one
  line that imports it.
- Every decision is a file in `docs/decisions`, and an index lists them all.
- The repository root holds four documents, and every other document is in
  `docs/`.
- golangci-lint runs with `default: all`, and a reason stands beside every
  linter it turns off.
- The skills `simple-english` and `go-pedantry` are committed as copies in
  `.agents/skills` and `.claude/skills`.
- Tests hold the documents together: every link resolves, the decision index
  is complete, and the prose follows the rules that a machine can check.
- A separate `test` module holds whatever needs a third party package or a
  container.

The module path stays `github.com/kenshaw/kmsd`. The maintainers chose it
over a move to `github.com/xo/kmsd`, which answers open question O4.

The tests that hold the documents are ports of the ones in dbmeta. A rule
that dbmeta learned and wrote down applies here when its reason applies here.
