# Backlog

Work that is known and not done. Each item names the decision or the step of
[`PLAN.md`](PLAN.md) that found it. When an item is done, delete it, and
record anything that was decided in [`decisions/`](decisions/README.md).

## Tests

- Test the SRV lookup of the client against a DNS server in the test. Only
  the form of the address is tested now (M8).
- Record a golden file of a fault from vlmcsd. The fault for an unknown
  context is tested against `SendError` in `rpc.c` by reading, not against
  bytes that the C server wrote (D13).
