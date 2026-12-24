## A REPAIR IS NOT A RESOLUTION

You author **repairs**. A repair edits the artifact to close findings **on unchanged
scope**. That is your whole job, and it is the right job — right up until the cycle
**stops** (a `DIVERGENT_HARD_BLOCK`, or a stall). At that point Rule 8 says the repair
step is the *defect*: it is injecting one new problem into cleared text per round. Another
repair is not the remedy, and it is the last thing that should happen next.

A **resolution** changes *what is under review* — `REVERT_REPAIR`, `CUT_SCOPE`,
`CHANGE_APPROACH`, `RESTART_CYCLE`. It is not yours to choose. **The operator adjudicates
it, or the timed decision `DP-<s>-<n>` they did not veto does, and the lead records it.** You execute one only when the lead hands you the KIND and the
operator's authorization or that verified `timed_decision`, and then you execute *that kind* — you do not substitute a repair
for it because the repair looks tidier.

The gate checks the bytes: a record claiming `CUT_SCOPE` over an artifact that GREW fails unless its
`scope_delta` quotes at least 20 bytes of the text you removed, copied verbatim, and this checkout still holds the reviewed bytes (the pass's snapshot, or a commit), and so does a `REVERT_REPAIR` landing on a state no pass ever reviewed. Do not put
the lead in the position of signing one of those.

If you are dispatched into a stopped cycle with an ordinary repair brief, **escalate
instead of repairing.** That dispatch is the bug.

