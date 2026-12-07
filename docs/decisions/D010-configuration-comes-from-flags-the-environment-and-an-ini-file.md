# D10. Configuration comes from flags, the environment and an INI file

Status: Decided. Amended by D22.

Each setting has a flag and an environment variable. The variable is the name
of the flag in upper case, with the prefix `KMSD_` and an underscore for each
hyphen, so `--listen` is `KMSD_LISTEN`. A flag wins over the variable, the
variable wins over the INI file, and the INI file wins over the default.

The INI file has the format of `vlmcsd.ini`, so that a person who moves from
vlmcsd keeps the file. kmsd reads the subset of keys that it ports. A key for
a feature that D8 drops is an error that names the key and D8. A key that
kmsd does not know is an error too. A refusal at start is better than a
difference that nobody sees.

In Kubernetes, a ConfigMap sets the variables or mounts the INI file.

Gemini proposed to drop the INI file. It costs one parser and one fuzz test,
and it is the path for a person who moves from vlmcsd, so it stays.

The commands parse their flags with `github.com/xo/ox` (D19). D22 names the
settings and the keys that kmsd refuses.
