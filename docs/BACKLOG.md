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
  `3b576817-7b75-4362-9e13-223f2d9e9c97` (D25). Only the volume license of
  the edition that sends an ID can name it. Read that license from the
  volume ISO of Windows 11 Enterprise LTSC 2024 or Windows 11 IoT Enterprise
  LTSC 2024, which only a volume license or a Visual Studio subscription
  gives. Until then, a client that sends either ID activates and is logged
  as unknown. These facts are known:
  - The KMS host licenses of Windows Server 2025 count both IDs. Windows 11
    24H2 carries the same licenses in its folder `csvlk-pack`.
  - The KMS host licenses of Windows Server 2022, build 20348, count
    neither ID. The KMS host licenses of Windows 10 and Windows 11 count
    the IDs up to Windows 10 2019 and not these two.
  - Microsoft lists Windows 11 Enterprise LTSC 2024 as the one client
    edition that a KMS host of Windows Server 2025 adds, in
    [KMS activation planning](https://learn.microsoft.com/en-us/windows-server/get-started/kms-activation-planning).
    That table does not list the IoT editions. Thus one ID is most likely
    Enterprise LTSC 2024 and the other IoT Enterprise LTSC 2024, but no
    file says which is which.
  - Neither ID is Windows 10 Enterprise LTSC 2021. Microsoft says that a
    KMS host of Windows Server 2022 activates the LTSC editions of
    Windows 10, and that host counts neither ID.
  - The evaluation ISO of Windows 11 Enterprise LTSC 2024 holds only the
    licenses of the evaluation editions. The ISOs of Windows 11 24H2 and
    Windows 10 22H2 hold no license of an LTSC edition. A web search for
    either ID found nothing.
- Add the CSVLK of Windows Server 2025, with the group 4919, and the host
  builds 20348 and 26100. A new CSVLK also needs a default ePID (D25).
