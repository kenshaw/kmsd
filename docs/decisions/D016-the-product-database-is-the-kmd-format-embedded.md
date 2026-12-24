# D16. The product database is the kmd format, embedded

Status: Decided. Amended by D24 and D25.

vlmcsd reads its applications, KMS IDs, SKUs, CSVLKs and host builds from
`vlmcsd.kmd`, a binary file of about 15 KB, and it also compiles a copy in.
kmsd embeds the file with `go:embed` and reads it at start. A flag names
another file in the same format, which replaces it.

The reader checks the magic, the version, every count and every offset before
it trusts them. A file that fails is an error at start, not at the first
request.

kmsd parses the file and does not translate it into Go source. A new `.kmd`
from upstream or from a fork then replaces it with no change to the code.

The file comes from upstream, and D18 permits the copy.

Gemini proposed to embed and parse the file, as here. A table in Go, generated
once and then kept by hand, was rejected, because it drifts from the format
that the forks of vlmcsd still publish.
