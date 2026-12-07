# D7. The RPC layer keeps NDR64, BTFN, alter-context and fragments

Status: Decided. Amended by D20.

vlmcsd accepts the NDR32 and NDR64 transfer syntaxes, answers bind time
feature negotiation (BTFN), handles alter-context, and reassembles fragments.
kmsd does the same.

A transfer syntax is the encoding that the two sides agree on in the bind.
BTFN is not a transfer syntax. It is an entry in the list of presentation
contexts whose syntax UUID carries flags, and the bind ack answers it.

A Windows client offers NDR64 and BTFN in its bind. A server that answers the
bind differently from vlmcsd changes the path that the client takes after it.
CI cannot run a Windows client, so the C server is the reference, and kmsd
answers as it does.

D20 corrects this decision. vlmcsd does not reassemble fragments, and kmsd
does not either. Flags turn NDR64 and BTFN off, as the flags of vlmcsd do, for tests and
for a client that fails with them.

Gemini proposed to drop NDR64, BTFN, alter-context and reassembly, because a
KMS message fits in one fragment and a client falls back to NDR32. Nothing
here can show that every Windows release falls back, and the cost of keeping
them is small. OpenAI agreed to keep them.
