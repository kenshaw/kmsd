# D11. A second port serves health, readiness and metrics

Status: Decided.

The KMS port speaks DCE/RPC, so an HTTP probe cannot use it, and a TCP probe
proves only that the socket accepts. `cmd/kmsd` serves a second port, the
operations port, with three paths:

The port is 9688 by default (D22).

- `/healthz` answers 200 while the process runs.
- `/readyz` answers 200 while the KMS listener accepts, and 503 from the
  moment the shutdown starts.
- `/metrics` answers in the Prometheus text format, written by hand. It
  counts requests by protocol version and product, responses by result,
  binds by transfer syntax, refusals by limit, and open connections.

A metric label never holds a CMID, an address or another value without a
bound, because each new value of a label is a new series.

Logs are JSON from `log/slog` on standard error. A log line holds a CMID or the
address of a client only at the debug level.

On SIGTERM, kmsd fails readiness, stops accepting, waits for open connections
up to a deadline, and then closes them. The deadline is configuration, and
`terminationGracePeriodSeconds` in the manifests is longer than it.
