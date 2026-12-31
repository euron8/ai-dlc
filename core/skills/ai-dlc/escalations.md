# Escalation Entry Format and Resolution Lifecycle

Referenced by SKILL.md Rule 12 and the team role files (`dev.md`,
`qa.md`, `architect.md`, `code-reviewer.md`). READ AND FOLLOW (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`) when
writing or resolving an escalation in `docs/escalations/pending.md`. The
three-tier decision (HARD_BLOCK / DECIDED_AUTONOMOUSLY / not-an-escalation)
that governs *whether* to escalate stays in SKILL.md Rule 12; this file
holds *how* to write and resolve one.

**Who the operator is.** The **operator** is the human driving the session.
It is NOT the lead and NOT any subagent. A message counts as an operator message
only when it originates from a human turn in the session transcript — the same
predicate `scripts/ai-dlc/go/ai-dlc steering cite` applies. Every role
file's "never prompt the human directly" rule and every `operator_authorization`
citation refer to this one party. A lead that writes a resolution on its own
authority has made a `DECIDED_AUTONOMOUSLY` call, whatever it labels it.

**Escalation entry format (append, do not overwrite):**

```
## [STORY-ID] [Teammate Name] - [Date/Time]
**Status:** HARD_BLOCK | DECIDED_AUTONOMOUSLY | DEFERRAL_REQUEST | OPERATOR_DECISION
**Blocker type:** [contradicts decision | requirement divergence | trade-off | missing requirement | scope change | deferral]
**Context:** [What you were doing when you hit the issue]
**Evidence observed:** [HARD_BLOCK REQUIRED: only concrete, directly-verifiable facts actually observed — log lines anchored to file:line, command output, measured values, tool results, file contents. Nothing inferred.]
**Assertion (beyond evidence):** [HARD_BLOCK REQUIRED: every claim, inference, or root-cause hypothesis that goes beyond the evidence above. If there is none, write "none — assertion equals evidence." A handoff successor MUST treat this field as unverified until independently re-confirmed.]
**Decision/Question:** [For DECIDED_AUTONOMOUSLY: what was decided and why. For HARD_BLOCK: the specific decision needed from the human]
**Options:** [If applicable, the options considered and their trade-offs]
**Impact if skipped:** [What happens if work continues without this answer]
**Core ambiguity:** [Optional; only when the entry resolves an ambiguity in an installed core file: <installed paths> — PC-S<N>-<SLUG>; the bare value `none` states there is none]
```

An entry that may waive a check (a FAIL_WAIVED verdict's `waiver_id`) names its sprint as `S<N>` in its header; without that token it cannot waive.

**Terminal statuses** (set at resolution, never at authorship): `RESOLVED | OVERRIDDEN | SUPPRESSED`

Those two lines — the `**Status:**` line in the format block above and the terminal
list here — are the CLOSED vocabulary. Every token an entry's `**Status:**` field may
carry appears in exactly one of them, and `scripts/ai-dlc/go/ai-dlc check escalation-status`
derives its set by reading them rather than restating it. A status outside the set is
malformed: `gate-validation.md` Check 2 branches on these tokens and has no else, so an
entry carrying a sixth token is not blocked, not surfaced and not recorded — Check 2
computes no verdict for it and reports PASS. Adding a token means editing one of these two
lines, which is the point.

The `Evidence observed:` / `Assertion (beyond evidence):` pair is
MANDATORY on every HARD_BLOCK. A HARD_BLOCK that conflates an observed
fact with an inferred root cause propagates the inference as settled
truth across a handoff or a checkpoint review — the successor or
operator then acts on an unverified assertion as if it were evidence.
Separating the two forces the filer to mark the verified floor
explicitly and quarantine every claim above it. A HARD_BLOCK missing
this pair is malformed and MUST be corrected before it is presented at
the production validation checkpoint. Rule 12 owns the tiers: only
HARD_BLOCK requires both fields populated; DECIDED_AUTONOMOUSLY and
DEFERRAL_REQUEST may leave `Assertion` as "none".

**Minimum mechanism (Rule 26(c)).** Failure caught: a HARD_BLOCK whose
root-cause hypothesis is stated as established fact, so a post-handoff
successor or the checkpoint operator acts on an unverified inference as
proven. False-positive cost: one line ("none — assertion equals
evidence") when a blocker genuinely has no inference beyond its
evidence. Removal condition: retire if handoffs and the production
validation checkpoint are both eliminated, or a separate verification
step independently re-confirms every root-cause claim before it can be
acted on.

An `OPERATOR_DECISION` entry is a non-scope operator decision a step raised and deferred to the
production validation checkpoint (`steps/sprint-review.md` files them); it defers no item, so it
names no locked requirement as deferred and blocks nothing.

**Resolution lifecycle:** HARD_BLOCK / DEFERRAL_REQUEST / OPERATOR_DECISION resolved by human
at the production validation checkpoint; status updated to RESOLVED with a
decision. A HARD_BLOCK on a locked requirement is the exception: it is
resolved BEFORE the checkpoint, which is not presented while it lacks a
recorded disposition — the lead files it on the timed route,
and the lead records the operator's disposition on the entry with its `Operator authorization:` citation
(`steps/deploy-validate.md` §5). The `requirement divergence` HARD_BLOCK
QA raises at gate 2 (`.claude/team-roles/appendix/qa-locked-requirements.md`) is filed by QA, not the
lead, and the lead puts it to the operator on the timed route
with no flag, then records the disposition on the entry.
That question marks one option `(Recommended)` and cites the entry it comes from by `path:line`.
The lead-interpretation `HARD_BLOCK` of `steps/requirements.md` §3 is the other exception: when the operator's captured answer is an exact Strike or Reword option, the lead files it `RESOLVED` with that disposition and its `Operator authorization:` citation, with no flag and no stop.
DECIDED_AUTONOMOUSLY reviewed by human
at the checkpoint; no action unless the decision was wrong, in which
case status updates to OVERRIDDEN with corrective direction.

**RESOLVED / OVERRIDDEN must CITE the operator.** A HARD_BLOCK exists
because the decision is the operator's; marking it `RESOLVED` (or a
DECIDED_AUTONOMOUSLY entry `OVERRIDDEN`) asserts the operator adjudicated
it. So the entry MUST carry a citation of the operator's own message —
not a paraphrase, not the lead's summary:

`**Operator authorization:** <ISO-8601 UTC ts> | "<verbatim quote of the operator's message, ≥12 chars after whitespace is collapsed; a short message is quoted whole, numbering included>"`

A message under 12 characters cannot be cited: ask the operator for a longer one.
At the gate, `scripts/ai-dlc/go/ai-dlc check escalation-resolution` verifies that
substring against the session transcript (this sprint's entries only;
legacy sprints are out of scope), using the same genuine-operator
predicate Rule 29 uses. A disposition-shaped quote (`Strike`, `Reword` or
`Confirm` plus one `LR-S<n>-<m>` id and nothing else) is the exception: it
verifies only as one whole AskUserQuestion answer, a trailing
` (Recommended)` ignored on either side, never as part of longer text. A `RESOLVED` you authored yourself, with no
operator message behind it, is not a resolution — it is a fabricated
disposition, and the gate FAILS on it. If you genuinely made the call,
its status is `DECIDED_AUTONOMOUSLY` (informational, non-blocking, no
citation required) — the honest label. An entry already committed as `HARD_BLOCK` is
not yours to relabel: without a released timed decision the gate FAILS on it.

**The timestamp is WHEN THE OPERATOR SPOKE, not when you wrote the line, and it
is verified.** The verifier bounds its scan to a window around it, so a citation
whose words the operator said hours away from the timestamp on this line is
refused with the quote intact. Rounding to the minute is fine; reaching for a
turn from another sitting is not.

The citation is written in the SAME edit that sets the status. An edit
flipping an entry to `RESOLVED` / `OVERRIDDEN` without the
`**Operator authorization:**` line is incomplete, not pending — never a
follow-up. The decay path is a handoff to a fresh session: a successor
lead cannot reconstruct a verbatim substring it never received, so a
citation deferred past the edit is not late, it is unrecoverable except
by asking the operator to repeat themselves.

**Timed decisions.** Where this file, a step or a gate check asks for
`**Operator authorization:**`, the record may carry `**Timed decision:** DP-<s>-<n>`
instead: the id of a decision put to the operator on the timed route
(`rule-bodies/rule-11.md`), shown for its whole window and not answered. A released timed
decision is a recorded disposition wherever a step asks for one. A record carrying both
lines is judged by its quote. An answer the operator types inside the window is the
decision, recorded as a quote above. One decision releases one record.

A `HARD_BLOCK` is put on that route when it is filed, with your recommendation, and only
the work it blocks waits. A value or an action only the operator can supply has no
recommendation to wait on: it stays open until they supply it.

1. File the decision's own entry with `scripts/ai-dlc/go/ai-dlc decision file`
   (`rule-bodies/rule-11.md`), and on the block's `(Recommended)` line put the literal its record needs, copied whole
   (one line may carry several):

   | Record | `verify --release` | Literal on the `(Recommended)` line |
   |---|---|---|
   | entry marked `RESOLVED` | `ENTRY "<header>"` | `RESOLVE <header without its ##>` |
   | entry marked `OVERRIDDEN` | `ENTRY "<header>"` | `WAIVE <header without its ##>` |
   | entry marked `SUPPRESSED` | `ENTRY "<header>"` | `SUPPRESS <catalog> <check-id> S<N>` |
   | lead-interpretation entry | `Confirm <LR id>`, `Strike <LR id>` or `Reword <LR id>` | the same words |
   | waived deferred AC | `WAIVE <story> <AC id>` | the same words |
   | held story | `HOLD <story key>` | the same words |
   | `<gate_nonce>.authorization.md`, as `timed_decision: DP-<s>-<n>` | `AUTHORIZE <gate_nonce>` | the same words |
   | edit of a core file | `CORE-EDIT <path>`, one per path | the same words |
   | trunk-audit finding passed | `AUDIT-PAST <full sha>` | the same words |
   | repair entry disposed `operator-ruling`, as `- ruling: DP-<s>-<n>` | `RULING <finding id> in <record>/<part>`, or `in <record>.md` with no part | the same words |
   | resolution record of a review series, as `timed_decision: DP-<s>-<n>` | `RESOLUTION <KIND> <pass file>` | `<KIND>` alone, opening the line; the pass file is named above the block's heading |
   | any other record a step names | `DECLARE <what> <value>` | the same words |

2. After its `**Proceeds at:**` time run
   `scripts/ai-dlc/go/ai-dlc decision proceed DP-<s>-<n> --release <literal>`, the id directly
   after the verb and the literal from the table word for word, a header as one quoted argument; for the
   resolution record of a review series the literal is the table's middle column, `RESOLUTION <KIND> <pass file>`. A
   block whose `(Recommended)` line lacks it is refused. Only for a decision no program reads, and
   no record will name, give `--release NONE`; it then releases no record. Only exit 0 releases anything. An exit 1 whose printed line opens `TIMED-ANSWERED` prints the reply the operator typed: apply that
   reply. On any other exit do not act: the printed line says what is missing.
   Before that time put `ai-dlc decision proceed DP-<s>-<n>` or
   `ai-dlc decision pre-act DP-<s>-<n>` in no tool call, quoted or not: the transcript can then
   date the act too early (`NOMATCH-ACTED-EARLY`), and only a fresh window releases it.

   When the operator types a reply to the decision before that time, do not wait and do not run
   `proceed`: run `scripts/ai-dlc/go/ai-dlc decision verify DP-<s>-<n>` at once, with no `--release`.
   It exits 1 with a `TIMED-ANSWERED` line, and its `BODY` lines carry the reply: apply that reply. An
   `ACT-BEFORE-REPLY` line says a `proceed` or `pre-act` came before the reply: where something was
   done on it that the reply does not want, undo it; where it cannot be undone, its remedy is a new
   decision.

   A line that opens `TIMED-UNNAMED-REPLY` says the operator wrote while several decisions were
   open and did not name this one, or that this one alone was open and the words name another. Its `BODY` lines carry the words: apply them to each decision they fit, quoted
   as the operator's own words, and put any other of those decisions again under a new id. A
   scope and a standing-ruling proposal take no quoted words: put them
   again. While another decision is open, say in the block of each of these two that the reply carries its own
   id: `Confirm scope S<N> DP-<s>-<n>` for a scope. `Confirm scope S<N>` typed alone is the scope decision's answer
   too, and prints `TIMED-ANSWERED`, where only that decision can be meant: run `decision verify` on it before
   anything else, write the scope's record, then set its window to closed. A message that names no decision, or an
   answer to another question, takes that answer back up to the first check. After it, only a message recorded for this
   decision does, one that names no decision while the window is open too. Any other the scope check
   prints on its `PASS` line, and a `LATER-MESSAGES` line carries it: read it, and where it changes the scope put
   the corrected scope as a new decision. Set the window of the old entry
   of each of these decisions, the ones the words fit and the ones put again, to
   `closed — DP-<s>-<n> — _bmad-output/operator-requests-history.md:<heading line of the reply's entry>`.
   An `OWN-REPLY` line carries a reply to this decision itself on its `SAID` lines, and a `LATER-UNNAMED-REPLY` line under a reply carries later words that
   named no decision. An `OTHER-UNNAMED-REPLY` line carries another message that named none, on its `SAID` lines: apply its words in the same way.
   Read all of them before you act. An `ACT-AFTER-REPLY` line says a `proceed` or `pre-act` came too early, after those words: where something was done on it that they do not want, undo it.

   When the call that ran `proceed` failed after `proceed` printed `MATCH`, run `proceed` again,
   alone in its call. After `--release NONE` do not: that decision is spent and releases no record.
3. Write the record with its `**Timed decision:**` line, then run
   `scripts/ai-dlc/go/ai-dlc decision verify DP-<s>-<n> --release <KIND> <target>`, exit 0 required.
   The gate asks the same question again.

A reply to the decision typed after you proceeded refuses its release until you dispose of it. When
the reply is the recommended literal itself, write `**Late answer:** <that message's heading>` in the
decision's entry. When it agrees in other words, quote it as `**Operator authorization:**` in place of
the `**Timed decision:**` line. When it disagrees, write `**Reversed:** <ts>` and undo the change. An
act already done that cannot be undone stands: `verify` prints the reply, and its remedy is a new
decision. A message that names no decision refuses nothing: `verify` prints it as
`LATE-OPERATOR-RECORD <ts> <heading>`. Read that message, and when it answers this decision write
`**Reversed:** <ts>` yourself.

Undo a released `ROUTE next S<N>` with `scripts/ai-dlc/go/ai-dlc deploy unroute <N>`. When it refuses because
sprint `<N+1>` has begun, nothing was undone: put what to do with that sprint's work as a new decision.
It puts the checkout back on the branch of sprint `<N>` and deletes the branch of sprint `<N+1>` while that branch holds no
work of its own.

A decision keeps its `DP-` id when it is shown again, with a new `**Proceeds at:**` and its whole
window, in the session that will act (after a resume, by a handoff's successor, or when its time went
stale), only while the operator has sent no reply since its first block. A bare resume or handoff
command, and a reply naming only another decision, are no reply to it. After any other reply, a
question included, a new proposal takes a new id and its own entry. So does a second try at a failed act that cannot be undone, except a merge, which
runs again under its own decision.

**An act that cannot be undone** carries `**Irreversible act:** <the exact command or operation>` and
`**Act performer:** lead` or `operator`; its block states the whole act and
`cannot be undone` on the `(Recommended)` line. Every decision filed at `deploy-validate.md` is
read as one unless its entry carries `**Reversible:** <the undo command>`. It is checked and run in
one call that you, the lead, make yourself and never a teammate,
`scripts/ai-dlc/go/ai-dlc decision pre-act DP-<s>-<n> -- '<the exact command>'`, the act as one quoted
argument, in the
session that put the block, within 24 hours of its time; the call writes `**Act check:**` and
`**Act result:**`. An act that is no single command takes the call without `--`, made by you
immediately before you dispatch it; when the operator types anything before the act starts, stop the
teammate and do not act. An act you decide not to take gets `**Not taken:** <reason>`. A MATCH on an act the
operator performs authorizes staging it, never firing it. A value of yours that will reach a live
system is recorded as `**Ships value:** <literal>`.

**Deferred through — a deferral's lifetime.** `**Deferred through:** S<n> | <id>[, <id>...]`
is the lifetime of an `approved-deferral` in two forms: a `steps/deploy-validate.md` section 3
item-6 smoke deferral, whose ids are the failing smoke test ids it defers, and a locked-requirement
deferral (`steps/deploy-validate.md` §5, `steps/retro.md` §4a, `steps/carry-over-evaluation.md` §4), whose ids are the `CO-` items it
parks; no other disposition carries it. It names the last sprint the `approved-deferral` covers
and is written on the entry in the same edit as its status. It is not a suppression: neither form
carries a `**Suppresses:**` or an `**Expires after:**` line. `steps/deploy-validate.md` section 3
items 2 and 6 own when the smoke form is written and when it releases a failing id;
`steps/carry-over-evaluation.md` §4 owns when a locked-requirement deferral is asked again.

**SUPPRESSED — an authorization to proceed past a failing check, with a
lifetime.** `RESOLVED` and `OVERRIDDEN` close a *question*. Neither closes a
*check*, and using one for that is how a red check stops being re-argued while
it is still red. Measured on the reference consumer: a `hard_block: true` check
failed at two consecutive planning gates and the pipeline proceeded past both
on a single operator turn, each passage logged as *"carried forward, none
re-litigated"*.

**What that measurement did NOT show, and it decides the mechanism:** the
check was not silenced. It ran at every gate and reported `FAIL` at every gate,
and the metrics record it. What was reused was the AUTHORIZATION. So the
lifetime here bounds how long an operator's *permission to proceed* stays in
force — not whether the check re-runs, which it already does. A suppression
that expires does not un-silence anything; it withdraws the licence to walk
past a verdict that is still red.

A `SUPPRESSED` entry MUST carry, in the same edit that sets the status:

```
**Suppresses:** [<catalog>] <check-id> — <check title>
**Expires after:** <n> gates
**Operator authorization:** <ISO-8601 UTC ts> | "<verbatim quote of the operator's message, ≥12 chars after whitespace is collapsed; a short message is quoted whole, numbering included>"
```

`<n>` defaults to 1 and may not exceed 3. **`<n>` counts gates RECORDED after the
authorization that recorded a row for the suppressed `[catalog] check` — the
gates whose manifest loaded it — and the gate whose checks are running is
recorded after they run, so an entry covers the authorizing gate and then `<n>`
more gates that run the check.** A gate type that does not load the check is not
charged; a `[catalog] check` no gate has ever recorded is charged every gate. `<catalog>` is `core` for a
distribution check and `extension:<file name>` for a consumer domain check: the name of the file under
`extensions/` that defines it, without its ending, not its `id:`. The check id must be one that
`enforcement-map.yaml` has: a project's check with a number core does not have cannot be suppressed,
and an entry for it is refused as `suppression-unknown-check`. `<catalog>` matches
the `GATE_METRIC v1` field `catalog` and is a join key, so it is
written the way the metrics write it. The `**Operator authorization:**` line
carries the identical grammar as the `RESOLVED`/`OVERRIDDEN` citation above, or the
entry carries `**Timed decision:**` in its place and its lifetime counts from that decision's
`**Proceeds at:**`; a suppression is an operator decision or it is nothing.

**Where that citation is VERIFIED, and where it is not.** The suppression check
(`scripts/ai-dlc/go/ai-dlc check suppressions`)
reads the line for its timestamp and does not decide whether the words were
said. The `gate-remediation-guard` check of `.claude/hooks/ai-dlc-hook.sh` verifies the quote against the harness
transcript corpus before it will treat an entry as covering a failing check, and
an entry it cannot verify covers nothing there. Check 26's validator applies the
same predicate to the same rows against the corpus its `--transcript-dir` names,
and an entry it cannot verify — or a gate run with no corpus at all — covers
nothing there either; it reads only checks whose enforcement-map `adjudication`
is `llm`. For every check, `script`-adjudicated ones included, Check 2's
`scripts/ai-dlc/go/ai-dlc check escalation-resolution` verifies the citation of each
`SUPPRESSED` entry in its scope, in `pending.md` and in the sibling
`pending-archive.md`, with the same predicate, and fails the gate on one it
cannot verify. Its scope is every entry whose header names the current
sprint, and every `SUPPRESSED` entry the suppression check lists in force at
this gate, whatever sprint its header names or none.
`scripts/ai-dlc/go/ai-dlc check escalation-resolution accepted` never counts a `SUPPRESSED` entry, because a suppression does
not authorize a core-layer change. The guard's corpus comes from the harness; the gate's is
the directory the lead's call site names, which is a stated limit of every
lead-run validator and not a second verification. Write the quote verbatim
from the operator's own turn: a paraphrase is indistinguishable from an
invention to both readers.

**A suppression names its target.** `RESOLVED` and `OVERRIDDEN` name none, and
that is the loophole: an entry may be closed on an operator's word while a
check id sits in its body, still failing, with nothing joining the two. So a
terminal entry that names a currently-failing check id and is NOT `SUPPRESSED`
is malformed — use `SUPPRESSED` and declare the target and the lifetime, or
resolve the underlying failure.

**Past expiry the entry authorizes nothing.** Once more than `<n>` gates have
recorded a row for the suppressed `[catalog] check` since the authorization
timestamp, counted as `**Expires after:**` defines above, a still-failing named
check is a live failure again and the gate must obtain fresh authorization. The prior
citation may not be re-cited; re-suppression is a new entry with a new operator
turn. Enforced by `scripts/ai-dlc/go/ai-dlc check suppressions` at Check 2t,
which counts those gates from `gate-metrics.jsonl` and re-reads the named
check's own recorded verdict — the PREVIOUS gate's, since Check 12 writes that
file after Check 2, and the FAIL names the row's `ts` — so a suppression whose cause has genuinely been
fixed costs nothing, and only one that is still red is stopped.

**Re-suppression supersedes the expired entry.** Another `SUPPRESSED` entry in
`pending.md` naming the same `[<catalog>] <check-id>`, with its own operator
turn (an authorization timestamp different from the expired entry's, earlier
or later), well-formed and within its own lifetime, stands the expired entry's
re-fire down at the gate it authorizes, and the check prints a
`WARN superseded:` line naming both entries. An `OVERRIDDEN` entry naming a
core check N is stood down by the same superseding entry only when Check N's
latest row is `FAIL_WAIVED` under an expired `SUPPRESSED` waiver that targets
`[core] N`; on a plain `FAIL` row for N the gate still fails on that
`OVERRIDDEN` entry. One operator turn buys one window, charged only by gates that
record a row for the suppressed `[catalog] check`, as `**Expires after:**`
defines above. Once the superseding entry is past its own `**Expires after:**`,
the check's latest recorded row decides: a `FAIL_WAIVED` row fires the expiry FAIL of whichever of the two entries it
names, a plain `FAIL` fires both, and a row that is not failing fires nothing. A
gate that does not load the check writes no row, so such a FAIL persists until
another operator turn, or until a gate that loads the check records it not
failing. The expired entry stays in `pending.md`: the terminal-entry
archival rule below covers only `RESOLVED` and `OVERRIDDEN` entries.
`scripts/ai-dlc/go/ai-dlc retro archive-escalations` refuses a list that names a
`SUPPRESSED` entry, in force or expired, and writes nothing. Moving one by hand buys
nothing, even when it was the last entry and `pending.md` is left absent or empty
beside the archive: when a check's latest row is `FAIL_WAIVED` under a `SUPPRESSED` entry
found only in `pending-archive.md`, Check 2t judges that entry as it judges a live
waiver. A waiver of another target fails; one stood down by an in-force
re-suppression in `pending.md` prints the same `WARN superseded:` line; any
other that is not in force fails. An archived `OVERRIDDEN` waiver is still
acquitted with a `NOTE`.

**A removed suppression still fails.** When a check's latest row is a plain `FAIL`
that Check 26 adopted under a `SUPPRESSED` entry, `pending.md` must still hold a
`SUPPRESSED` entry for that `[<catalog>] <check-id>`. With none there, because the
entry was deleted, archived or rewritten under another status, Check 2t fails and
names the check, and the archive when it holds the entry. The lead restores the
entry or moves it back. That clears the FAIL only while the entry is within its
lifetime; past it, the lead files a NEW entry on fresh authorization.

A repaired check that `gate arms --repaired` takes is named to it, with its restored entry left `SUPPRESSED`.

Past its lifetime, any other check needs the new entry, repaired or not.

**A story's failure is held.** A `FAIL` or `FAIL_WAIVED` row that names a story holds its check for that story until a newer row of that story reads `PASS`, a newer row naming no story reads `PASS`, or a later sprint records the check.

Another story's `PASS` does not clear it, and neither does the same story's `NA` or `DEFERRED` row.

Only implementation gate 3 names a story on its rows, and it records a held story's repair with `gate transition <story> 3 --repaired <check id>`.

**A suppression is not extended in place.** The gate that lets a failure through under a
`SUPPRESSED` entry, by suppression or by waiver, records the entry's heading, lifetime and
authorization time on the check's row in `gate-metrics.jsonl`. While the check's latest row is such
a failure, Check 2t fails on an entry with that heading whose `**Expires after:**` is larger, or
whose authorization time is later, than the first gate recorded, and on a waiver that was
`SUPPRESSED` and now reads `OVERRIDDEN`. The lead writes the old values back; more time is a NEW entry under a heading of its own, on fresh authorization.

**An escalated check is covered the same way.** The `adjudication: llm` checks
are adopted only through Check 26, whose validator asks the same check's
in-force list before it blocks on a per-check `FAIL`; a FAIL the adjudicator
recorded stays recorded, and an in-force entry naming `[<catalog>] <check-id>`
in the verdict's own catalog is what lets the gate proceed past it. An entry
that names the wrong catalog, is malformed, or is past its lifetime covers
nothing there, exactly as at Check 2t.

**In force also means not dated in the future.** The lifetime counts gates
recorded after the authorization timestamp, so an entry authorized at a future
date would count none until then and never expire. An entry whose
`**Operator authorization:**` timestamp is more than two hours (7200 s, a fixed
bound) later than the clock is not in force anywhere: the in-force list does not hold
it, it supersedes nothing, it acquits no terminal entry, and at Check 2t it fails
by name. Write the timestamp of the operator turn itself.

**AC verification-category-change disclosure.** When resolving a
HARD_BLOCK changes how an acceptance criterion is verified — moving it
between verification categories (e.g. discriminator → smoke-only,
directly-tested → deferred/deploy-pending, hard-gate → advisory) — the
resolution MUST state the change explicitly for operator acknowledgement:
`AC <N> verification category <old> → <new>. Operator ack Y/N`. A
category change lowers or relocates the evidence bar the operator
originally signed off on; slipping it through inside a HARD_BLOCK fix
without an explicit ack silently downgrades the acceptance contract. The
operator's `Y` is required before the resolution closes; a `N` returns
the AC to its prior category. Governed by SKILL.md Rule 12.

**Permanent-default change disclosure.** When resolving a HARD_BLOCK
changes a PERMANENT DEFAULT — a standing policy the pipeline keeps
applying after the entry closes (model routing, a config default, a
gate's severity, a role's `/model` pin) — the resolution MUST state the
change and its ongoing cost for operator acknowledgement:
`Permanent default <name> changed <old> → <new>. Ongoing cost: <what it
now affects on every future run>. Operator ack Y/N`. A point fix pays its
cost once; a permanent-default change keeps charging on every future run,
so folding it silently into a HARD_BLOCK resolution hides a standing
policy change inside a one-time fix. The operator's `Y` is required
before the resolution closes; a `N` reverts the default. Same enforcement
path as the sibling above — the `RESOLVED`/`OVERRIDDEN` operator citation
(`scripts/ai-dlc/go/ai-dlc check escalation-resolution`) is what makes a fabricated ack fail.
Governed by SKILL.md Rule 12.

**Authorization-premise invalidation disclosure.** When an event later in
the sprint shows that an outcome named in an earlier RESOLVED/OVERRIDDEN
authorization did not occur, do not absorb the change in gate-log prose.
File a new `HARD_BLOCK` entry citing the earlier authorization (its entry
header and its timestamp) and the invalidating event, and put the question back to the
operator before the affected work reaches deploy-validate or the
Production Validation Checkpoint. The operator may restate the original.
No mechanism enforces this: whether an outcome was the premise of an
authorization is a judgment about intent. Governed by SKILL.md Rule 12.

**Terminal-entry archival (Rule 25(a)/(c) — move, never delete).** Once
an entry reaches a terminal status — RESOLVED or OVERRIDDEN — it is
MOVED (cut-and-paste, verbatim) out of the live `pending.md` into a dated
escalation archive (`docs/escalations/pending-archive.md`) at retro
close. The live `pending.md` holds only OPEN escalations (HARD_BLOCK
awaiting sign-off, DEFERRAL_REQUEST awaiting disposition). Nothing is
dropped — the union of live + archive preserves every entry — but the
gate-read that scans `pending.md` for open blockers stays bounded to what
is actually open, not the full resolved history. This is the escalation
log's instance of the Rule 25 no-loss archival family.

**Minimum mechanism (Rule 26(c)).** Failure caught: an unbounded
`pending.md` where each gate re-reads the entire resolved history to find
the few open blockers, and where a stale RESOLVED entry can be misread as
still-open. False-positive cost: one cut-and-paste per terminal entry at
retro close. Removal condition: retire once escalation status is tracked
in a store that filters open-vs-terminal at query time rather than by
file partition.
