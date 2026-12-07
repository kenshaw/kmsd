# D23. The small differences from vlmcsd

Status: Decided.

D17 says that each difference from vlmcsd is a decision. The port found
these. None changes a byte that a client and vlmcsd exchange when vlmcsd
works, and the cross tests of D13 hold that.

| Where | vlmcsd | kmsd | Why |
| --- | --- | --- | --- |
| a bind whose count of contexts is larger than its bytes | the count times 44 can wrap in 32 bits, and the server then reads past the PDU | the check is in 64 bits, and the server closes the connection | D15 |
| `EPidIndex` of a product in the database | not checked, and a wrong one reads past the CSVLKs | checked when the file is read | D15 and D16 |
| a list of the database whose entries end past the file | only its start is checked | the whole list is checked | D15 and D16 |
| a random host build when no build agrees with the NDR64 setting | `getRandomServerType` loops for ever | a build from all of them | a hang is never right |
| a random ePID from a CSVLK whose two key IDs are equal, or whose two dates are equal | a division by zero | the lower key ID, or the date | a crash is never right |
| the random numbers | `rand` and `rand32` of the C library | 4 bytes from the source of D14. Where the C code calls `rand`, kmsd uses the top 31 bits | with a source that repeats what the oracle wrote, kmsd gives the same numbers as the C code (D21) |
| the return code of a response whose data is not a whole count of 4 bytes | the client reads it after the pad | the client reads it where the server writes it, after the data | no KMS response has such a size, so neither form runs |
| a byte that the C code never sets: the pad of the bind ack, of a fault and after the workstation name | whatever was in memory | zero | D21 |
| the ePID of a response longer than 63 characters | a PIDSize of 0 | refused at start | a setting that cannot work fails at start (D10) |
| the logs | text lines, or verbose text | JSON with `log/slog`, and a CMID or an address only at the debug level | D11 |

The client counts the call ID from 2 on each connection. vlmcs counts it
for the whole process, so its second connection starts higher. A server
does not check the call ID of a new connection.
