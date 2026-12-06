# Progress

This file records where the work stands, so that a session that ends or
crashes can resume. Update it when a piece of work starts or ends. Work that is
known and not done goes in [`BACKLOG.md`](BACKLOG.md), and a decision goes in
[`decisions/`](decisions/README.md).

## Where the work stands

Step M0 of [`PLAN.md`](PLAN.md) is done: the repository, the documents, the
decisions, the lint configuration, the CI workflow, the agent skills and the
tests that hold the documents together. No code of the port exists yet.

On 2026-12-06 the maintainers accepted the plan, which made D1 to D17
Decided, and answered the open questions O1 to O6. D18 and D19 record the
answers that needed a decision of their own.

The next step is M1, the oracle.

## How the plan was made

The plan came from a reading of the C source at the reference commit and a
review by two other models on 2026-12-04. Gemini 3.1 Pro answered eight
questions about the port. GPT-6 Astra reviewed the draft plan point by point.
DeepSeek was asked and did not answer, because the account had no balance.
Where a model was wrong about the C source, the decision says so, as D6 does
for the key length of V4.
