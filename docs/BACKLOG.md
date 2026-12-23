# Backlog

Work that is known and not done. Each item names the decision or the step of
[`PLAN.md`](PLAN.md) that found it. When an item is done, delete it, and
record anything that was decided in [`decisions/`](decisions/README.md).

## Before the first release

- The embedded product database is the one of vlmcsd at the commit of D1,
  and it ends at Office 2019. Office 2024 activates, but kmsd does not know
  its KMS ID. It logs the product as unknown, answers with the ePID of the
  Windows CSVLK, and refuses it at the whitelisting levels 1 and 3. Office
  2021 is likely the same. Windows 11 activates as its Windows 10 group.
  Decide whether to add the newer products, which is a difference from
  vlmcsd (D17).

## Tests

- Test the SRV lookup of the client against a DNS server in the test. Only
  the form of the address is tested now (M8).
- Record a golden file of a fault from vlmcsd. The fault for an unknown
  context is tested against `SendError` in `rpc.c` by reading, not against
  bytes that the C server wrote (D13).
