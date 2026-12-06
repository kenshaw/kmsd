# D19. The commands use xo/ox

Status: Amends D4.

Open question O3 asked which library parses the flags of the two commands.
The maintainers chose `github.com/xo/ox`, as dbtpl uses. ox has no
requirement of its own.

So the root module requires `github.com/xo/ox`, and only the packages under
`cmd/` import it. The library packages, which are the root package,
`rijndael`, `kmd`, `rpc`, `server` and `client`, still import the standard
library and nothing else. depguard holds both rules, with one list for
`cmd/` and one for the rest.

A program that imports the library builds no ox code, because Go compiles
only the packages that a program imports.

ox also reads an INI file and the environment. The commands use it for the
order of D10, if it keeps that order and refuses the keys that D10 refuses.
