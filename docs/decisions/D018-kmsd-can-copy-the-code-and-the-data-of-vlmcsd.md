# D18. kmsd can copy the code and the data of vlmcsd

Status: Decided.

The vlmcsd repository has no license file. Open question O1 asked whether
kmsd can port its code line by line, and whether it can copy `vlmcsd.kmd` and
the tables of `kmsdata.c`. The maintainers answered yes to both.

So kmsd embeds the product database of the reference commit as it is (D16),
and the Go code can follow the C code function by function. A port that
follows the C closely is easier to check against it.

A file, a table or a key that kmsd copies from the C source says where it came
from, in a comment or in a file beside it: the C file and the name of the
table or the constant in that file. A reader can then find it in `upstream/`.
