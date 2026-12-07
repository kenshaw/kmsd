# D20. The RPC layer does not reassemble fragments

Status: Amends D7.

D7 said that vlmcsd reassembles fragments. It does not. `rpcServer` in
`rpc.c` reads one PDU of the length in its header and answers it, and
`checkRpcHeader` says "vlmcsd does not support fragmented packets". The
reading of the C source that wrote D7 was wrong.

So kmsd does what vlmcsd does. The server reads one PDU, and the client
sends a request in one PDU with the flags first and last both set. A KMS
request is at most 284 bytes with its RPC header, far below the fragment
size of 5840 that both sides offer in the bind, so a client never needs a
second fragment.

The limits of D15 for reassembly are not needed. The limit on the length of
one PDU stays: the server closes the connection when a request is longer
than `MAX_REQUEST_SIZE` plus the size of `RPC_REQUEST64`, as `rpcServer`
does.

The cross tests of D13 do not send a fragmented request.
