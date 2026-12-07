# Backlog

Work that is known and not done. Each item names the decision or the step of
[`PLAN.md`](PLAN.md) that found it. When an item is done, delete it, and
record anything that was decided in [`decisions/`](decisions/README.md).

## Before the first release

- Add the secrets `DOCKERHUB_USERNAME` and `DOCKERHUB_TOKEN` to the
  repository on GitHub, so that the workflow Image can publish (D12).
- Watch the first runs of the workflows Test and Image on GitHub. They ran
  only as their commands, on a laptop.
- Activate a real Windows client and a real Office client against kmsd, and
  record the result in [`PROGRESS.md`](PROGRESS.md). CI cannot run one (D13).

## Tests

- Test the SRV lookup of the client against a DNS server in the test. Only
  the form of the address is tested now (M8).
- Record a golden file of a fault from vlmcsd. The fault for an unknown
  context is tested against `SendError` in `rpc.c` by reading, not against
  bytes that the C server wrote (D13).
