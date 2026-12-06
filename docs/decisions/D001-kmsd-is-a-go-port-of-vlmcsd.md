# D1. kmsd is a Go port of vlmcsd

Status: Decided.

vlmcsd is a KMS emulator written in C, about 22,000 lines. KMS, the Key
Management Service, is the protocol that Windows and Office use to activate a
volume licensed copy against a server on the local network. The project at
<https://github.com/Wind4/vlmcsd> has no commit after July 2023.

kmsd ports it to Go. The reference is commit
`70e03572b254688b8c3557f898e7ebd765d29ae1` of 2023-07-28, the last commit on
its default branch. Every statement here about how vlmcsd behaves means that
commit. [`UPSTREAM.md`](../UPSTREAM.md) says where to read it and maps its
files to the packages here.
