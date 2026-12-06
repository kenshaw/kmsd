# D9. Replicas are stateless

Status: Decided.

vlmcsd answers the count of active clients in one of two ways. With the
setting `MaintainClients`, it keeps a list of client machine IDs (CMIDs) for
each application and counts them, in memory that its forked workers share.
Without it, which is the default, it answers the larger of two numbers: twice
the minimum count that the client asks for, and the `MinActiveClients` of the
CSVLK in the product database. A CSVLK is the key that a real KMS host holds.

kmsd ports the default and not the list. Each replica answers from the request
and the product database alone, so any replica gives a client the same count,
and a Service can spread clients over replicas with no shared store.

The ePIDs and the HWID are configuration, not state (D10). Every replica gets
the same values, so that every replica gives the same answer.

Gemini proposed to answer a fixed count of 50. That differs from vlmcsd for a
product whose policy asks for more than 25 clients, and the cross tests of D13
compare against vlmcsd. kmsd computes the count as `kms.c` does.

If a maintainer wants `MaintainClients`, it needs a store that replicas share,
and that is a new decision.
