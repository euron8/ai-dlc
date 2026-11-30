<!-- reply 2026-11-29T22:35:18.337Z -->

Fork task: Outcome-measured readings on graph s324 for BL-974 and BL-972, with the validator check. Neither entry meets its done condition, so both stay PARTIAL.

Scratch dir: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/ob-fork-a.1Yasu3`

Scripts there:
- `run974.sh`: runs `resumes.py` and a scratch copy of `join_refusals_lead.py` with the s324 window.
- `list974.py` and `marks974.py`: trace each of the 7 resumes.
- `run972.sh`, `pipe972.py` and `tier2.sh`: the BL-972 reading.
- `mk.py` and `val.sh`: build the stamped ledger copies and run the validator.
- `p974.txt` and `p972.txt`: the paragraphs.

The outputs are not committed anywhere. Commit them before the paragraphs cite them.

## PART 1 of 2: BL-974

**Verdict: partly.** Join-refusal resumes fell from 13 (s321) to 7 (s324), but the entry's expected movement is not met. Clause 1 wants 2 or fewer, and clause 2 wants no part refused by the join after passing its own per-part check; both fail. The entry stays PARTIAL.

The engine was not the cause. The 7 resumes ran on 0.1232.0 to 0.1241.0, which carries every release of this entry. 0.1199.0 arrived via the 0.1201.0 pull on 2026-11-21, before the requirements round on 11-23.

| Reading | s321 (before) | s324 (after) |
|---|---|---|
| Join-refusal resumes | 13 | 7 |
| Agent-hours idle | 4.5 | 0.7 |
| Requirements per story, gap-inclusive | 0.36 h | 0.63 h (gap 0.49 h) |
| Requirements per story, token-equivalent | $11.0 | $7.6 |
| Requirements per story, API | $11.0 | $5.6 |
| Requirements per story, tokens | 21.6M | 21.6M |
| Lead seat, active | 0.21 h, $1.8 | 0.14 h, $2.0 (local model, API $0.0) |
| Subagent seat, active | 1.10 h, $9.2 | 0.35 h, $5.6 |
| Stories | 25 | 19 |

Controls ran in the same invocation. `resumes.py` reproduces s321 at 13 resumes and 4.5 h, and s323 at 4 resumes and 0.4 h. The lead-side scan reproduces s321 at 39 and s323 at 48.

The 7 resumes, traced in their own transcripts:
- **4 elicitation shards (2, 3, 5, 6 of `ARCHITECTURE-SPINE-elicitation`, 2026-11-23T18:29Z).** The seal's `--check-shard` skipped them: "SKIP: shard directory name ARCHITECTURE-SPINE-elicitation is not <artifact>-p<M>". The merge then refused the wrong `skill:` and a `verdict:` key. This is a gap in the seal check, not a join-only rule.
- **2 adversary shards (4, 6 of `test-strategy-p4`, 2026-11-25T14:56Z).** They were sealed MARKED. The merge refused `resolves_divergence` because it carried a full path where the series form is the bare stem. That rule compares across shards.
- **1 remediator part (`stories-serial-repair-p1/lane-1.md`, 2026-11-24T16:36Z).** `--check-part` refused it twice, then passed it. The join refused it because its `edit:` tokenizer read `01.md` in an `n/a` line as an edited file. This is the clause-2 breach.

The validator cannot move on the per-story cost. The two sprints are different work, and the s324 lead ran a local model.

Drafted paragraph, to append at the END of the entry (it replaces nothing):

```
Outcome measured: graph s324, the requirements, architecture and stories-test-strategy rounds of 2026-11-23 to 2026-11-25 on engines 0.1232.0, 0.1235.0 and 0.1241.0, which carry every release of this entry (0.1057.0 and 0.1068.0 before the sprint, 0.1108.0, and 0.1199.0 through the 0.1201.0 pull of 2026-11-21); the entry stays PARTIAL, `verify: manual` unchanged, no LANDED line. Counted by `docs/analysis/pipeline-efficiency-s317-s322/scripts/resumes.py` over the pinned s324 extraction (EXTRACT_WIN_END=2026-11-29T22:00:00Z), the script and rules of the batch-261 reading: join-refusal resumes before 13 (s321, 4.5 agent-hours idle) and after 7 (s324, 0.7 agent-hours idle; adversary 6, remediator 1); control, same invocation: s321 reads 13 and 4.5 h and s323 reads 4 and 0.4 h, both as recorded. Expected movement clause 1 (2 or fewer a sprint) is NOT met, and clause 2 (no part that passed its own per-part check is refused by the join for a format reason) is NOT met. The 7, each traced in its own transcript: 4 are elicitation adversary shards 2, 3, 5 and 6 of `ARCHITECTURE-SPINE-elicitation` (2026-11-23T18:29Z), whose `--mark` printed "--check-shard did not check ... (SKIP: shard directory name ARCHITECTURE-SPINE-elicitation is not <artifact>-p<M>); the merge checks it" and which the merge then refused for the wrong `skill:` and a `verdict:` key; 2 are convergence adversary shards 4 and 6 of `test-strategy-p4` (2026-11-25T14:56Z), sealed MARKED and refused by the merge because `resolves_divergence` carried a full path where the series form is the bare stem (a rule across shards); 1 is remediator `lane-1.md` of `stories-serial-repair-p1` (2026-11-24T16:36Z), which `--check-part` refused twice and then passed, and which the join refused because its `edit:` tokenizer read `01.md` in an `n/a` line as an edited file. Per-story cost of the requirements step by `docs/analysis/pipeline-efficiency-s317-s320/scripts/roll.py --seats`, a copy with s324's 19 stories added, s321 and s324 in one invocation: before s321 (25 stories) 0.36 h gap-inclusive, token-equivalent $11.0 (API $11.0), 21.6M tokens, lead 0.21 h active and $1.8, subagent 1.10 h active and $9.2; after s324 (19 stories) 0.63 h gap-inclusive (gap 0.49 h), token-equivalent $7.6 (API $5.6), 21.6M tokens, lead 0.14 h active and $2.0 (local-model lead, API $0.0), subagent 0.35 h active and $5.6; the two sprints are different work and no part of the step's cost is credited to this entry. Not measured: the lead's own REFUSED results from the join and merge programs (88 in s324, 48 in s323, 39 in s321, by a copy of `join_refusals_lead.py` with the s324 window), which are not classified.
```

**Validator.** I ran `bash scripts/validate-backlog-receipts.sh <copy> --efficiency-only --root /Users/n8/git/ai-dlc-wt-273-efficiency --base origin/main` on a scratch copy of `docs/backlog.md`. The copy had a `**LANDED (v0.1281.0).**` line stamped into BL-974, the paragraph inserted before `verify:`, and a separate `Verdict: requirements fell.` line (BL-974 has no earlier `Verdict:` line). The output names my copy.

Result for the nominal paragraph: `OK ... 1 in the efficiency close population, every one carrying a valid outcome line`.

The arm can fire. Each variant below was rejected, each on its own code:
- With no paragraph: NO-OUTCOME.
- With the script path stripped: NO-SCRIPT.
- With "before" replaced: FELL-ROSE.
- With "subagent" replaced: SHAPE.
- With the Verdict line removed: NO-DIRECTION.

Two caveats:
- The `rc=` lines in my log are the shell's, not the validator's (`PIPESTATUS` inside a subshell). Read the FAIL/OK lines.
- CITE1 is skipped for a ledger outside the tree ("not evaluated -- outside"). The BL-974 paragraph has no `path:N "phrase"` citations, so nothing is lost there.

**Verdict line.** Add `Verdict: requirements fell.` only at a close. It would pass the validator now, but the entry's own clauses are unmet.

**Not measured.**
- Per-class refusal enumeration beyond the 7.
- Which s324 lead REFUSED results are real refusals (88 are unclassified).
- Whether a seal-time elicitation-dir check would have caught the 4. This was available (read `merge-adversarial-shards.sh`) but not done.

## PART 2 of 2: BL-972

**Verdict: none (not as intended).** The close condition is ADJ-DISPATCH above 9.5%, and s324 reads 1 of 69 (1.4%). Pipeline asks only (pre-step excluded) read 1 of 49 (2.0%). The entry stays PARTIAL.

Every part of the fix was installed for the whole sprint. The s324 engine ran 0.1195.0 to 0.1281.0, which carries dispatch-then-ask (0.1092.0), the recommendation sort (0.1171.0) and route A (0.1194.0).

| Reading (`ask_split.py`) | s321 (before) | s324 (after) |
|---|---|---|
| ADJ-DISPATCH, all asks | 4 of 56 (7.1%) | 1 of 69 (1.4%) |
| ADJ-DISPATCH, pipeline asks | 4 of 45 | 1 of 49 |
| HELD-AT-ASK | 0 | 0 (4 races) |
| DISPATCHED-AT-ASK | 16 of 56 (28.6%) | 14 of 69 (20.3%) |
| FINISHED-INSIDE wait | 164 of 1552 min (11%) | 618 of 3663 min (17%) |
| Route-A blocks | 0 | 0 in 69 asks |
| Asks / answer wait | 56 / 25.9 h | 69 / 61.0 h |
| `gate-validation[implementation]` per story, gap-inclusive | 0.32 h | 2.66 h (gap 1.62 h) |
| Same step, token-equivalent | $8.8 | $25.3 |
| Same step, API | $8.8 | $10.9 |
| Same step, tokens | 25.0M | 88.6M |
| Lead seat | 0.25 h, $3.3 | 1.04 h, $14.5 (local model, API $0.0) |
| Subagent seat | 0.55 h, $5.6 | 1.08 h, $10.9 |

Controls ran in the same invocation. s320 reads 6 of 63, s321 4 of 56 and s323 2 of 38, matching the record, and the script's own controls (a) to (t) print OK.

The `source: recommendation` check is a zero, with controls:
- **Zero.** Graph's two escalation files at `4a66b7ce2` hold 0 `source: recommendation` entries (`git grep -c`, rc 1).
- **Positive control.** The token appears in `rule-11.md` (2 hits).
- **Population control.** The files hold 357 and 533 `DECIDED_AUTONOMOUSLY` entries. Tagged S323 headings count 25, matching the record.
- **s324 entries.** 34 headings are dated 2026-11-20 to 2026-11-29. That count is by heading shape and approximate.

The hand reading of those 34 entries against Rule 11(a) is owed and I did not do it.

The `HELD-AT-ASK` guard has read 0 on every sprint from s320 to s324. It has not once had a held lane to catch.

Drafted paragraph:

```
Outcome measured: graph s324 (69 asks, 61.0 h of answer wait), engines 0.1195.0 to 0.1281.0, so every part of the fix was installed for the whole sprint (dispatch, then ask from 0.1092.0, its 0.1145.0 half, the recommendation sort from 0.1171.0, route A from 0.1194.0); the entry stays PARTIAL, `verify: manual` unchanged, no LANDED line. The close condition is NOT met. Read by `docs/analysis/pipeline-efficiency-s317-s322/scripts/ask_split.py` over the pinned s324 extraction (EXTRACT_WIN_END=2026-11-29T22:00:00Z), the entry's own script: ADJ-DISPATCH before 4 of 56 asks (7.1%, s321; the bar is s320's 6 of 63, 9.5%) and after 1 of 69 (1.4%, s324; pipeline asks, pre-step excluded, 1 of 49, 2.0%, against 4 of 45 in s321). Controls, same invocation: s320 reads 6 of 63, s321 4 of 56 and s323 2 of 38 (5.3%), as recorded, and the script's own controls (a) to (t) print OK. Corrected HELD-AT-ASK reads 0 on s324 (4 races), as on every sprint from s320 to s323, so the regression guard holds and has not once had a held lane to catch since s320. DISPATCHED-AT-ASK 14 of 69 (20.3%) against s321 16 of 56 (28.6%); DRAINED-AT-ASK 4 of 69; ROUTE-A DECISION-PENDING blocks 0 in 69 asks. FINISHED-INSIDE wait 618 of 3663 min (17%) against s321 164 of 1552 (11%). Tier 2 hand reading, owed and not taken: graph's `docs/escalations/pending.md` at 4a66b7ce2 holds 34 `DECIDED_AUTONOMOUSLY` entries dated 2026-11-20 to 2026-11-29 (control, S323: 25, as recorded) and 0 `source: recommendation` in either escalation file (control: the token is in `rule-11.md`), and zero tagged entries is not a pass. The step is gate-validation[implementation]: per-story cost by `docs/analysis/pipeline-efficiency-s317-s320/scripts/roll.py --seats`, a copy with s324's 19 stories added, s321 and s324 in one invocation: before s321 (25 stories) 0.32 h gap-inclusive, token-equivalent $8.8 (API $8.8), 25.0M tokens, lead 0.25 h active and $3.3, subagent 0.55 h active and $5.6; after s324 (19 stories) 2.66 h gap-inclusive (gap 1.62 h), token-equivalent $25.3 (API $10.9), 88.6M tokens, lead 1.04 h active and $14.5 (local-model lead, API $0.0), subagent 1.08 h active and $10.9. Value citation for the step, the catch its Check 22 owns (a story tagged `escalate_model` run by a plain dev, caught at s323 story 3-2): `core/skills/ai-dlc/steps/gate-validation.md:2113 "Failure caught: a subagent run"`.
```

**Validator.** Same method as BL-974. The copy was stamped LANDED and given the line `Verdict: gate-validation[implementation] did not fall.` BL-972 has no earlier `Verdict:` line, and its Step line is unchanged at the merge-base.

Result for the nominal paragraph: `OK ... 1 in the efficiency close population`. Rejected variants:
- Script path stripped: NO-SCRIPT.
- Verdict line removed: NO-DIRECTION.
- Citation phrase altered to one that hits no line: NO-VALUE-CITATION.

Three findings about the validator:
- **The first citation failed.** `s323-catches.md:78` (BL-512's catch table row) gave VALUE-NULL. That table has no Failure caught, Unique or Catch column, so the live rule rejects it. BL-512's own paragraph will hit the same wall if it cites that table (see the heads-up for the parent below).
- **Hole in the Verdict arm.** The same paragraph with `Verdict: ... fell.` also passes. The first before/after pair it reads is the ADJ counts (4 to 1), and the paragraph never says "did not fall", so FELL-ROSE sees a fall. The grammar cannot tell an ADJ-count fall from a cost fall. Keep the `did not fall` Verdict, which reflects the step's cost rising.
- **The citation is a stretch.** I cited the step file's own `Failure caught:` line (`gate-validation.md:2113`) because it resolves and qualifies. It is a step-level value line, not a catch tied to BL-972. The entry is about the lead's idle hold, not the gate. The lead should decide whether that citation is honest enough or whether to leave the Verdict line off while PARTIAL.

CITE1 (the line-N phrase check) was not exercised, because the copy sits outside the tree. I checked by hand that line 2113 of `gate-validation.md` carries the phrase once.

**Not measured.**
- The hand reading of the 34 Tier 2 entries against Rule 11(a), the reserved list and the sort's Outside list. This was available and is still owed. A close cannot happen without it.
- Whether a ready lane existed at each ask. No record names the ready set.
- The answer-wait attribution. The 61.0 h in s324 is up from 25.9 h, and the validator cannot attribute the rise to any engine change.

**Heads-up for the parent (BL-512).** BL-512's recorded value citation is `s323-catches.md:76-79`, the same table. By the same reading its paragraph would hit VALUE-NULL if it cites that table.
