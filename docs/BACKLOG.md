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

## The database

- Name the KMS IDs `e85ee727-69c4-4528-99d2-216b0f065e38` and
  `3b576817-7b75-4362-9e13-223f2d9e9c97`. The KMS host of Windows Server
  2025 activates them, and no license file at hand names the product that
  sends them. A volume license file of an LTSC edition of 2024 can name them
  (D25).
- Add the CSVLK of Windows Server 2025, with the group 4919, and the host
  builds 20348 and 26100. A new CSVLK also needs a default ePID (D25).
