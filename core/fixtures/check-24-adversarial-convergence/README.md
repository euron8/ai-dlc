# Fixture: Check 24 — adversarial cycle convergence

## The bypass this fixture reproduces

v0.46.0 told the adversary that "a clean verdict is a valid outcome, and on a
later pass it is the expected one." It did not give the adversary a **field** to
say so in. `SKILL_INVOCATION_PROVENANCE v1` had no verdict key at all, so the
role invented one per pass — and the invented vocabulary had no success value.

The measured result, on S289's `research-requirements` cycle:

| Pass | CRITICAL | What it stamped |
|---|---|---|
| 1 | 3 | *(no verdict field emitted at all)* |
| 2 | 4 | `exit_condition_met: NO` ← a different key than pass 3 used |
| 3 | 7 | `verdict: EXIT CONDITION NOT MET` |
| 4 | **0** | `verdict: EXIT CONDITION NOT MET` ← **the identical string** |

Pass 4's prose says *"The repair wave converged… I probed the repair hard and it
holds."* Its residue was 0 CRITICAL, 0 MAJOR, 2 MINOR. Under the severity ladder
in `team-roles/adversary.md` — where **MINOR / NIT is the nitpick bucket** — and
the step's exit condition of *"continue until only nitpicks remain,"* the exit
condition **was met**. The adversary refused to say so in the field, because the
field had no word for it. The lead read the prose instead, applied the two
one-line deletions, and passed the §5 planning gate.

**So the gate passed while the last adversarial artifact of record said the exit
condition was not met.** Termination came from the lead overriding the
adversary's own field. Nothing counted a CRITICAL; nothing read a verdict.

Two other defects hid in the same series and are also caught here: CRITICALs rose
3 → 4 → 7 pass-over-pass with no escalation (Rule 8: *divergence is a HARD_BLOCK,
not a reason for another pass*), and two of the four passes were un-adjudicable
because they emitted no `verdict:` key.

## Cases seeded

`seed.sh` builds five throwaway pass-series under a temp dir. `run.sh` asserts
the validator's verdict on each. Exit 0 iff all five are correct.

| Case | Shape | Must |
|---|---|---|
| `converged` | 3 → 1 → 0 CRITICAL, last pass `EXIT_CONDITION_MET` | **PASS** |
| `nitpicks-remain` | last pass 0C/0M but **5 MINOR**, stamps `EXIT_CONDITION_MET` | **PASS** |
| `refused-to-converge` | last pass 0C/0M, stamps `EXIT_CONDITION_NOT_MET` | **FAIL** (B) |
| `divergent` | CRITICALs 3 → 6, no `DIVERGENT_HARD_BLOCK` | **FAIL** (C) |
| `no-verdict` | pass emits no `verdict:` key | **FAIL** (A) |

### The case that decides whether the script is shippable

`nitpicks-remain` is the decoy. A naive implementation reads "the cycle must
converge" as "the last pass must have zero findings" and fails any series with
MINORs left — which would make the exit condition *"continue until only nitpicks
remain"* unreachable all over again, in a new place. That is the v0.46.0 bug
reintroduced one layer down. The validator must PASS a clean-but-nitpicky
terminal pass, and the only thing separating it from `refused-to-converge` is the
verdict the adversary stamped. That is the whole point: **the residue decides
whether the verdict is honest; the verdict decides whether the gate opens.**

## v0.103.0 — arm H, the repair-record differential

A converging series proves findings **fell**, which proves a repair happened between
those passes. `carry-over-evaluation.md` §3a fences that repair to a `remediator`
subagent (*"the lead does not repair the artifact itself"*) delivered as a repair record
the next pass verifies against. Arm H asserts the record exists and is structured — and
the two cases that prove it is real are a **differential**:

| Case | Shape | Must |
|---|---|---|
| `repaired-delegated` | 2C/1M → 0C/1M → 0C/0M MET, **with** `s1-brief-repair-p1/p2.md` | **PASS** |
| `repaired-inline-no-record` | the SAME series, **no** repair records | **FAIL** (H) |
| `repair-record-empty` | same series, p1's record is narrative prose, not structured | **FAIL** (H) |

`repaired-delegated` and `repaired-inline-no-record` carry **byte-identical pass series**;
the only difference on disk is the two repair records. A validator that reads the series
instead of statting the record cannot separate them — neutralize arm H and
`repaired-inline-no-record` flips to exit 0. This is the S295 defect: a lead that repairs inline leaves a series indistinguishable
from a delegated one, and arms A–G pass over it.

## v0.355.0 — the field reader, pinned from both sides, and joined to what is taught

The three cases above all seeded the field headings **plain** — `- disposition:` — which is
the form `remediator.md` teaches and the form arm H read. So the fixture was green over its
own blind spot for nine releases: markdown puts emphasis on a field name, the reference
consumer wrote `- **disposition:**` in **413 of 977** field lines, and the bracket class
`[[:space:]-]` does not contain `*`. **37 of that consumer's 74 repair records read
UNSTRUCTURED, and 35 of the 37 carry all three fields in plain sight.** Arm H fired on 10 of
its 46 live series; it was a false positive against the house style on 5 of them.

A fixture seeded from what its reader accepts asserts nothing about what its reader rejects.
Three cases now hold the reader between two walls it cannot pass through at once:

| Case | Shape | Must |
|---|---|---|
| `repaired-delegated-bold` | the SAME series again, records in the house style `- **disposition:**` | **PASS** |
| `repair-record-off-label` | emphasis is fine, but `- **edit sites:**`, `- derivation (qualifier):`, `### Derivation 1 —` | **FAIL** (H) |
| `H-BIND` | runs the validator's own `repair_field` on `remediator.md`'s own template lines | **PASS** |

Narrow the reader back and `repaired-delegated-bold` goes red. Widen it to any line
mentioning the word and `repair-record-off-label` does. **Neither can move alone**, which is
the whole guarantee: the anchor is what keeps arm H able to fire, not the tightness of the
class, and an arm H that cannot fire reads exactly like one that passed.

`H-BIND` is the third side. The two cases above prove the reader accepts the bold form; they
do not prove that form is the one `remediator.md` TEACHES — and for nine releases it was not.
So `H-BIND` **evals the one-line `repair_field` definition out of the validator** and applies
it to the three field lines it extracts from the template, plus their bold and italic twins.
It runs that code rather than a copy: a restated regex could be wrong in the fixture and right
in the validator, and the join would report clean. Its controls — prose, an absent file, and
the renamed fields — are what stop a `repair_field` that returns 0 unconditionally from
passing every other assertion. `gate-validation.md`, which states the same three labels to the
lead, is joined by `requirements-step` arm (k).

**A zero here is not a finding.** If the definition were renamed, or the template reworded,
every assertion would pass over an empty set and report clean — so the extraction counts are
guarded (`want 1` definition, `want 3` template lines) and a miss says `FIXTURE BROKEN`. That
guard fired on this arm's first run: the draft used `\|` alternation, which is a GNU sed
extension and matches nothing under BSD sed, and it extracted 0 lines.

## Pass 1 has no previous pass — the seed gap that hid a live misfire

`findings_critical_prior_scope` partitions a pass's CRITICALs into "in text the previous
pass also reviewed" and "in scope added since". Arm D counts a pass as **growth** when
`crit > prior` and turns a nonzero count into the **MOVING ARTIFACT** remedy: *freeze the
artifact, cut the added scope.*

**Pass 1 has no previous pass**, so an honest `findings_critical_prior_scope: 0` there is
not added scope — it is the absence of a comparison. Counted anyway, every mid-cycle gate
run of a series whose first pass found a CRITICAL was told to freeze an artifact that had
not moved and cut scope it had not added. Arm C's comparison one line above was already
guarded with `[ -n "$PREV_CRIT" ]`; the increment was not.

**Every case in this fixture declared pass 1 with `prior == crit`** — the one shape that
cannot reach the pass-1 branch. Measured over the reference consumer's pass-1 adversarial
artifacts, 68 declare the field: **28 report more CRITICALs than prior scope** (27 of them
at prior exactly 0) against 40 declaring `prior == crit`. The seeded shape was the one that
cannot fire, and the common one had no case at all.

| Case | Shape | Must |
|---|---|---|
| `pass1-honest-zero-unconverged` | p1 1C at prior 0, p2 clears it, terminal `NOT_MET` on 2 blocking MAJOR | **FAIL** (D), with the **generic** remedy |
| `pass1-honest-zero-converges` | the same p1, p2 converges | **PASS** — near-miss control |
| `pass1-honest-zero-then-growth` | the same p1, p2 finds 3C against 1 in prior scope | **FAIL** (D), with **MOVING ARTIFACT** |
| `scope-grew-at-zero-prior` | p1 `prior == crit`, p2 finds 3C at prior **0** | **FAIL** (D), with **MOVING ARTIFACT** |
| `series-starts-at-pass2` | no p1 on disk; p2 1C at prior 0, p3 clears it | **FAIL** (D), with the **generic** remedy |

**The exit code cannot be the assertion on the first of them.** It exits 1 before the guard
(arm D, moving artifact) and 1 after it (arm D, generic) — only the MESSAGE separates the
two validators, so the case asserts the generic remedy is present and both moving-artifact
tokens are absent, each against `pass1-honest-zero-then-growth` as a live control.

**Two of the four cases exist because two WRONG FIXES pass the other two.** Both are
guards a careful author would write, and neither is what the arm needs:

- **`[ "$prior" -gt 0 ]`** — "no previous pass" spelled as "prior is nonzero". Every case
  seeded before `scope-grew-at-zero-prior` puts its pass-2 growth at `prior > 0`, so this
  passes all of them — and it also drops the *purest* moving-artifact signal there is, a
  pass none of whose CRITICALs sit in previously reviewed text. The consumer has **11 such
  passes across 9 series**.
- **`pass number == 1`** — true of pass 1 and false of nothing else, so it counts the first
  file of a series that starts higher. Of the consumer's **84** adversarial series, **5**
  have no pass 1 on disk; 2 of those are multi-pass and can reach arm D as a series.

**A dead arm was found writing this.** Both `stall-preempts-d` and `ceiling-preempts-d`
grep the validator's output for the absence of `Either run another pass to a clean
verdict` — a phrase arm D's message **wraps across a newline** and therefore never emits.
Measured: 0 occurrences in the validator, against a control of 1 for the single-line
`Do not pass the gate by overriding the field in prose.` Both arms were passing on an
absence that no input could ever produce. They now key on the single-line token, and
`D-generic-at-pass1` is the positive control that the token appears at all.

## Arm K — a sharded artifact's TERMINAL pass must be the sharded one

Arm K reads only the terminal pass of a series over a multi-file artifact opened after the
sharding stamp. Each case is a small git repo `seed.sh` stamps at 0.663.0, so the arm can date
the series against the release that introduced sharding.

| Case | Shape | Must |
|---|---|---|
| `shard-recovered` | unsharded p1, then the sharded MET p2 the remedy prescribes | **PASS** — terminal keying, not every-pass keying |
| `shard-terminal-unsharded` | sharded p1, then a whole-subject TERMINAL p2 written after the stamp | **FAIL** (K), naming the terminal pass; `--cycle-state` stays `CONVERGED` (arm K is gate-only) |
| `shard-legacy` | the series opened before the stamp | **PASS**, with `PENDING (K -- SHARD)` printed and not counted |

`shard-recovered` is the cell that separates terminal keying from every-pass keying. Under the
latter it exits 1 on p1 forever, which is a remedy the arm prints and the gate cannot accept.

## Arm G across the two stamped forms of `invoked_at`

The reference consumer stamps `invoked_at` to the second and, on a few passes, with a fractional
second. Arm G orders passes by `at_key` — the seconds prefix plus the fraction right-padded to
nine digits — which the validator owns and `merge-adversarial-shards.sh` evals from it. Each
pair sits inside one second, because a different-second pair orders the same under every
comparison and cannot discriminate.

| Case | Shape | Must |
|---|---|---|
| `chrono-fraction-forward` | `19Z` then `19.497Z` | **PASS**, G silent |
| `chrono-fraction-equal` | `19.000Z` then `19Z` — the same instant | **PASS**, G silent |
| `chrono-fraction-backward` | `19.497Z` then `19Z` — written 497 ms first | **FAIL** (G) |

Each wrong comparison moves a different cell (`forward backward equal`): shipped `- G -`,
raw string `G - -` (the BL-371 defect), `Z` stripped `- G G`.

## Arm F on a sharded series — `artifact_sha` compared per story

A pass joined by `merge-adversarial-shards.sh` carries `artifact_sha: <stem>=<sha> ...`, and the
resolution record the lead writes may list the stories in any order. The validator keys a list
by its pairs sorted by stem (`sha_key`), so two lists are equal exactly when every story carries
the same sha.

| Case | Shape | Must |
|---|---|---|
| `sharded-revert-reordered` | REVERT_REPAIR back to p1's pairs, stories listed in reverse order | **PASS** |
| `sharded-revert-partial` | story 1 reverted, story 2 lands on a sha no pass notarized | **FAIL** (F5); `--cycle-state` DIVERGENT/3 |

The old `tr -cd '0-9a-fA-F'` read glued the hex letters of the stem names onto the shas, so the
reordered case read F4 "never saw" while the partial case still failed on F5.

## Files beside the passes, and a record's after-state (unit `after`)

`capped-focus-md` and `capped-txt` put a file that carries a pass number and is no pass beside a capped
series: each is covered by one of the two name tests alone, and `--cycle-state` must still answer CAPPED/3.
`capped-focus-stem` is the near-miss: an artifact named `focus`, whose passes are passes.

The `after-*` cases are one series, a hard-blocked p2 and its resolution record, varied in the record's after
fields and in the pass behind it.

| Cases | Shape | `--cycle-state` |
|---|---|---|
| `after-term-change`, `-cut` | PENDING on the terminal pass's record, CHANGE_APPROACH and CUT_SCOPE | RESOLVED/0; the gate names it as unfilled |
| `after-term-revert`, `-restart`, `-prefix-sha`, `-prefix-bytes` | PENDING on a kind that takes none; `PENDING-REPAIR-000` | UNFILLED/3, the fix per kind in a third tab field |
| `after-term-falsecite` | the refused value under a citation nobody typed | DIVERGENT/3 |
| `capped-prefix`, `capped-prefix-walked` | the refused value on a capped last pass, without and with an earlier capped pass walked past | UNFILLED/3, CAPPED/3 |
| `after-revert-read-ok`, `-read-other`, `-pending` | a revert to p1, and what the next pass read | CONTINUE/0, UNFILLED/3, UNFILLED/3 |
| `after-unread-pending`, `-filled` | the record of a pass no arm reads | UNFILLED/3 and gate 1, once; gate 0 |
| `after-next-pending`, `-bytes`, `-mismatch`, `-unrepaired`, `after-list-mismatch`, `after-reopen` | a pass followed a record that is unfilled or names other bytes | UNFILLED/3, the fix in a third tab field |
| `after-next-filled`, `-nosha`, `after-list-match` | their accepting twins | CONTINUE/0, two fields |
| `after-ceiling-unfilled`, `-filled`, `-refused` | two unanchored releases | UNFILLED, CEILING, CEILING |
| `after-met-pending`, `-filled` | the verification pass stamped MET | UNFILLED/3 and gate 1; CONVERGED/0 and gate 0 |

The unit runs in the shard that holds `pair`, which asks `--cycle-state` of every seeded case: each of these states
is run once and both read it.

## The prose-only arms live in `requirements-step`

Three arms read step prose and nothing this fixture seeds: the test-strategy series bound from
Check 24's text to the program (BL-723, formerly unit `tstrat`), `gate-validation.md`'s statement
of arm H's three labels (formerly H-BIND's fourth arm), and the `J3_SUCCESSORS` binding to the step
files (J3-MAP). They are `requirements-step` arms (m), (k) and (l), keyed on the steps directory
there, so an edit to that prose no longer re-runs these six shards.

## The `skill:` field in the seeded blocks is INERT — do not read it as coverage

v0.58.0 changed the seeded blocks to `skill: ai-dlc-adversary-review`, because that is
what a real convergence pass now stamps. **This fixture does not test that, and cannot.**
`validate-adversarial-convergence.sh` never reads `skill:` — it reads `verdict`,
`findings_*`, and the pass number in the *filename*, and nothing else. Change the value to
anything at all and this fixture stays green.

That is a property worth stating rather than leaving to be rediscovered: Check 24 is
name-blind, so the v0.58.0 identifier change could not break it, and no assertion here
would have caught it if it could. The enum and the solo rung are `check-17-bypass`'s job
(V6/V7/V8). Keeping the value current keeps the corpus honest; it does not make it a test.

## Removal condition

Retire when the adversary's report template is GENERATED from the severity ladder
rather than hand-stamped per pass, so the verdict cannot disagree with the
residue it sits next to.
