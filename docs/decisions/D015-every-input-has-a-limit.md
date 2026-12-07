# D15. Every input has a limit

Status: Decided.

The server is on a network and KMS has no authentication, so every input has
a bound:

- a cap on open connections, and on open connections from one address
- a read deadline, a write deadline and an idle deadline on every connection
- a cap on the size of one PDU. There is no reassembly to limit, because
  kmsd does not reassemble fragments (D20)
- a check of each length against the bytes that are left, in every reader,
  before it allocates

Each limit is configuration with a default, and each refusal is a metric
(D11). vlmcsd has two of these limits, the maximum count of workers and the
connection timeout, and kmsd takes their defaults from it.

Every parser of input from the network or from a file has a fuzz test: the
PDU and message parsers, the `.kmd` reader and the INI reader.
