<!-- reply 2026-12-23T06:48:49.339Z -->

**Tools, serial tails and advisor, s327 to 2026-12-23T06:00Z (every s327 pipeline step ran engine 0.1350.0)**

**Summary**
- The advisor does catch real defects in subagent deliverables. Keep it for remediator, adversary and tea. The part to consider cutting is the first of the two consults.
- Subagent advice cost $297 (599 successful consults). At most 2.4 h of wall went to time when every running subagent was waiting on advice. The lead's own consults add at most 0.88 h.
- The agents' self-reports are credible for "caught", but no line ever says "ignored", and 36% of subagent consults returned no advice.
- The largest tool-side delay is the serial work after a parallel repair: 5.6 h from the end of the parallel wave to the end of the serial tail, against 1.4 h for the waves themselves.
- The 300 s gate holds are gone. No false "stalled" report appeared in s327.

Scripts and outputs are in `/private/tmp/claude-501/s/993211726063/scratchpad/tools-advisor.X4l5jk/` (`README.txt` there). Paths starting `core/` are in the ai-dlc tree at `/private/tmp/claude-501/s/993211726063/scratchpad/eff`.

## 1. Advisor consult outcomes

**The rule.** BL-1265 item 19 and decision (d) say only "run one sprint, then decide keep or cut on that evidence". There is no numeric threshold, so the verdicts below are my judgement. The line that shipped is at `core/team-roles/adversary.md:264-269`, the same in 19 role files.

**Coverage** (`consults.py out 325,326,327`)

| Sprint | Consults | Success | Error | No result | Success with an outcome line |
|---|---|---|---|---|---|
| s325 | 749 | 535 | 179 | 35 | 0 |
| s326 | 323 | 265 | 37 | 21 | 0 |
| s327 | 936 | 599 | 221 | 116 | 487 (81.3%) |

s327 classes, as a share of successes: caught 124, adjusted 320, confirmed 43, ignored 0.

**Per role** (`c_an.py`; dollars at opus $4/$20; advisor input is never cached, so the cache-write rate does not matter)

| Role | Consults / OK / error | Lined | C / A / F | $ | $ per caught | Median s |
|---|---|---|---|---|---|---|
| adversary | 492 / 322 / 92 | 282 | 23 / 228 / 31 | 182.2 | 7.92 | 59 |
| remediator | 294 / 191 / 72 | 143 | 86 / 49 / 8 | 68.0 | 0.79 | 43 |
| tea | 62 / 36 / 24 | 30 | 8 / 21 / 1 | 17.1 | 2.14 | 64 |
| architect | 55 / 23 / 30 | 17 | 5 / 10 / 2 | 10.3 | 2.06 | 67 |
| pm | 11 / 8 / 1 | 6 | 1 / 4 / 1 | 6.1 | 6.1 | 107 |
| analyst | 8 / 8 / 0 | 2 | 1 / 1 / 0 | 7.3 | 7.3 | 131 |
| gate-adjudicator | 6 / 6 / 0 | 6 | 0 / 6 / 0 | 2.4 | none | 62 |
| all subagents | 936 / 599 / 221 | 487 | 124 / 320 / 43 | 296.9 | 2.39 | 57 |

The total matches the `roll.txt` s327 ADVISOR line. Successful subagent consults took 39,360 agent-seconds, about 317 s per caught.

**What the catches are.** I read all 124 caught lines and tagged each from its one-line self-report. These are my tags, not measurements.

| Tag | Count | Meaning |
|---|---|---|
| Content defect | 78 | A wrong claim, wrong edit, scope breach or omission in the deliverable |
| Unverified only | 25 | An unrun or underived claim, with no error shown |
| Record mechanics | 21 | The record's own `advisor:`, `derivations:` or header lines, or its format |

- Cost per content-defect catch is $3.81 overall.
- All 21 record-mechanics catches are remediator ones. Some are the record's `advisor:` header being false, an error the consult requirement itself creates.
- **Named content catches**, with the diff opened for each:

| Catch | What changed |
|---|---|
| Remediator part 5 (`a2d20fdb`) | A widened locked tolerance band was reverted to `0 <= …` |
| Remediator coe section 5 | An option marked DECIDED_AUTONOMOUSLY was relabelled RECOMMENDATION |
| Remediator coe section 6 | Operator-owned options recorded as repaired; an underived count got its fence |
| Remediator p2 part 2 (`a28a…`) | A gap-fill inside a locked LR id was replaced by the LR's own text |
| Remediator (`aa25…`) | An open obligation that had been dropped was restored |
| Remediator lane 4 (`a060…`) | An acceptance criterion stubbed `fetch_executions`, which would have hidden story 2.2's edits; it now uses real storage |
| Adversary p1 cross (`ae62…`) | A wrong MINOR count was fixed; a finding re-opening locked D-3 was demoted |
| Adversary p2 part 3 | A "byte-identical" claim that was never run, and was false, was removed |

- **Self-report credibility** (`c_cred.py`): after a "caught", the agent re-edited a file it had already written in 23/23 adversary, 56/80 remediator and 8/8 tea cases. After a "confirmed" the figures are 5/27, 1/6 and 1/1. The signal discriminates.
- **Limit:** "ignored" is 0 of 487, so the self-report probably leans towards showing that the advice was used.

**Sample of other lines.** I read 49 random adjusted and confirmed lines (`sample.txt`).
- About 10 show a changed finding or plan content, such as a finding dropped or added.
- The rest are process steps: read the appendix, verify cites, fix formats.
- Across all 228 adversary "adjusted" lines, 28 contain drop, regrade, narrow or add wording. On reading them, most are real finding-level changes, about two dozen. These are catches filed as "adjusted", so the adversary's real yield is roughly double its 23 "caught", about $4 each.

**First consult against later ones.** This covers agents with two or more successful consults.
- The first consult: 180 of them, $95.3, 3.8 agent-hours, and at most 0.81 h of wall (the all-consults-waiting figure falls from 2.44 h to 1.63 h).
- It produced 3 "caught" and 135 "adjusted". Of 20 sampled "adjusted", most read as "reading X before writing".
- "Caught" can hardly fire before a draft exists, so the low count alone does not justify the cut. The content of the adjustments is what supports it.

**Verdicts**

| Role | Verdict | Why |
|---|---|---|
| remediator | Keep | 46 content catches, the best value |
| adversary | Keep the pre-deliverable consult; drop the first | Removes false findings before repair |
| tea | Keep | 7 content catches, for example an unpinned mutant shape |
| architect | Keep the later consult | 4 content catches; one RED set had omitted AC1 and the AC4 out-of-bounds test |
| pm | Keep | Caught unbuildable fixture specs and a self-matching scan; n=8 |
| analyst | Cut candidate | $7.3, 131 s median, one catch of an unverified claim only |
| gate-adjudicator | Keep for now | No "caught" in 6, but checks were added and a wrong verdict is costly; n too small |
| Others (at most 3 consults each) | No verdict | |

The first-consult change is in the advisor paragraph of the 19 `core/team-roles/*.md` files (`adversary.md:262-263`), which invariant I122 binds byte-identical.

**The lead** (s327)
- 167 consults, 158 successful: 142 in pipeline time and 16 during engine updates. 3,632 s in all, 3,165 s with no subagent alive.
- 72 of the 158 (46%) were the first consult after a compaction.
- Dollars: only 12 hosted consults are priced ($9.3, outside the pipeline bucket). The 146 MCP consults carry no usage record.
- **Classification of the 72, a coarse floor** from the first five text blocks after each:
  - About 11 caught a wrong claim or state, for example "the join never ran; my verification turn reported unverified numbers".
  - About 8 had advice built on a stale or truncated transcript.
  - The rest led to verification steps with nothing shown wrong.
  - This is not comparable with s326's 37/92, which read the advice in full.
- The other 86 lead consults are not classified.
- **DEFECT:** the lead has no outcome-line duty (`consult-outcome` has 0 hits in `core/skills/ai-dlc/SKILL.md` against 19 role files), so decision (d) has no lead evidence.

## 2. Tool runtime (`t_an.py`)

| | Pipeline | Update |
|---|---|---|
| Lead tool time, without operator questions | 4.55 h | 0.86 h |
| `git commit` | 141 calls, 2,984 s | 12 calls, 26 s |
| `git push` | 25 calls, 1,348 s | 31 calls, 79 s |

- Subagent tool time without nested `Agent` calls is 14.38 h by this sum. That includes the dispatcher seats' own waits.
- **Commits:** the median is about 22.5 s for the whole Bash call, and calls that only add and commit total 2,240 s over 108 calls. The only pre-commit hook is gitleaks (`/Users/n8/git/graph/.pre-commit-config.yaml:19-24`), but the recorded output carries no durations, so the cause is **unattributed**. Dec 23 commits have a 1.8 s median.
- **Pushes:** 6 calls over 30 s account for 1,112 s. The longest hit the 600 s tool limit, so it is a floor.

Largest scripts by total seconds (`t_an.out`; a command is named by the first script or git verb in it, so app-code names there are mostly greps):
- **Lead:** `snapshot-update.sh` 544 s over 483 calls, `layer-drift.sh` 520 s over 21 (update work by its name), `validate-gate-adjudication.sh` 367 s over 18, `check-owed-derivations.sh` 286 s over 9, join 271 s over 298, `handoff-run.sh` 259 s over 22, merge 256 s over 133.
- **Subagents:** `wait-for-deliverable.sh` 1,735 s over 832, `validate-artifact-derivations.sh` 1,432 s over 916.
- **Identical repeats** by one agent within 30 minutes are trivial: derivation validation 96 repeats, 67 s; `gate-run.sh` 4 repeats, 79 s.
- **Calls over 120 s:** 117, 7.54 h. About 6.8 h is the stories dispatcher seats waiting on their own `Agent` children. The rest are mainly 2 pushes (728 s), 3 `validate-gate-adjudication.sh` (361 s) and 2 `handoff-run.sh` (241 s).

## 3. Serial tails (`waves2.py`)

Times run from dispatch to each seat's last Write or Edit. The requirements p4 wave of Dec 13 22:03 is excluded: the lead stopped its agents to ask the operator.

| Wave type | Waves / seats | Median per wave: first / median / last (min) | Last minus median, summed |
|---|---|---|---|
| Adversarial | 20 / 191 | 2.1 / 4.4 / 8.9 | 1.64 h |
| Repair parts | 19 / 159 | 0.8 / 1.4 / 3.9 | 0.82 h |
| Party | 4 / 150 | 0.4 / 2.2 / 9.9 | 0.56 h |
| Elicitation | 4 / 41 | 2.7 / 4.5 / 9.8 | 0.34 h |

- **Serial lane and fan-in:** 37 lane spawns (2.3 agent-hours, 2.0 min median) and 22 fan-ins (2.46 agent-hours, 4.4 min median).
- After the 19 repair waves, the time from wave end to the last lane or fan-in end totals **5.58 h** (median about 15 min a round) against **1.36 h** of wave. The 5.58 h includes lead time between the steps.
- `serial_tail.py`: remediator-alone time is 6.07 h in s327 (s326 2.12 h, s325 5.64 h). Of the 4.98 h at width 1, 2.77 h is single-lane rounds and 1.50 h is fan-in.

**`wait-for-deliverable.sh`:** 831 `--mark` seals (1,101 s) and 172 waits (723 s).

**False STALLED (BL-1358): 0 in s327.** Controls: 36 `WAITING` lines in the same window, and 1 `TEAMMATE STALLED` before it. The scan reads line-start text in tool results only.

## 4. Gate holds

s327 had **3 holds, 47 s** in total (16 s each). s326 had 4 of about 300 s (1,206 s) and s325 had 1 (301 s). The five in the brief are across both sprints, not s326 alone. The saving against the old rule is about 14 minutes. Delivered.

## 5. Suite admission

- No `ci-local.sh` execution: all 20 matches are reads (control: 165 `git commit` calls).
- **One direct full-directory run:** an adversary ran `pytest rebalancer/tests -q -n 6` in a scratch clone, 171 s, with no wrapper.
- The lead ran `test-deploy-validate-runners.sh` (longest 120 s).
- No admission wait was seen on those calls.

## 6. Opportunities (per sprint to date, all UPPER BOUND)

| # | Tier | Change | Wall | Dollars | Where |
|---|---|---|---|---|---|
| 1 | DEFECT | Split the serial lane and fan-in after repair (BL-716) | 1.40 h (2 ways) to 2.11 h (4 ways) | $0; splitting adds spawns, not priced | lane plan in `core/scripts/join-remediator-shards.sh` (`LANE-COUNT` emitted at :3074) |
| 2 | NOTE | Cut round stragglers | 3.36 h if every wave ended at its median, which is not attainable | $0 | no single line; needs a straggler rule |
| 3 | NOTE | Speed up graph commits (graph-side, operator's) | 0.83 h | $0 | `.pre-commit-config.yaml:19-24`, cause unattributed |
| 4 | DEFECT | Drop the first advisor consult | 0.81 h | $95 | 19 role files, `adversary.md:262-263` |
| 5 | NOTE | Cut the analyst consult | at most 0.27 h, mostly overlapping row 4 | $7.3 | `core/team-roles/analyst.md` |
| 6 | DEFECT | Render the repair record's header lines by script and put the appendix read in the brief | not sized | not sized | `core/scripts/gen-round-briefs.sh` (line not located) |
| 7 | NOTE | Advisor rate limits: 221 errors and 116 no-result out of 936 | 201 s of error time | errored consults unpriced | row 4 also lowers the load |

For row 6, the evidence is that 28 of 143 remediator lines and 68 of 282 adversary lines mention the appendix, and 77 of 143 remediator lines mention headers, derivations or fences.

## Not measured

- The dollars for the 146 lead MCP consults: not in transcripts.
- What the advice said to subagents: it is redacted.
- The cause of the 22 s commits: needs a timing run, which is barred.
- The 86 non-post-compaction lead consults: available in `lead.txt`, not read.
- Full-advice reading of the lead's consults: available, not done.
- Diffs for the other 116 caught lines: available, only 8 opened.
- The next adversary pass's findings for each catch, to see whether it would have found the same thing anyway: available, not checked.
