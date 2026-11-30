# Pipeline efficiency through graph sprint 324: did the optimizations work, where the time goes now, and what to do next

Measured 2026-11-29 (batch 273). To update this analysis, follow
[`../plans/pipeline-efficiency-analysis.md`](../plans/pipeline-efficiency-analysis.md).
That runbook names the readers, the controls and the reconciliation that must run before any figure here is republished.

This extends [`pipeline-efficiency-s317-s322.md`](pipeline-efficiency-s317-s322.md) and
[`pipeline-efficiency-s323-opportunities-b261.md`](pipeline-efficiency-s323-opportunities-b261.md) through graph sprint 324,
which closed on 2026-11-29 at graph `main` `4a66b7ce2`. It answers three questions: which of the earlier optimizations are
built, whether they had their intended effect on wall clock and cost, and where the next gains are (wall clock first, tokens
second). Nothing was written to graph and no pull was dispatched. The readers' findings are committed verbatim under
[`pipeline-efficiency-s324-opportunities-b273/findings/`](pipeline-efficiency-s324-opportunities-b273/findings/), and their
scripts under `steps/`.

## 2. Answer

1. **Sprint 324 took 142.2 in-session hours for 19 stories, against 75.4 hours for 18 stories in s323. The doubling is waiting
   on the operator.** Operator wait was 74.7 h against 20.3 h. Everything else was 3.55 h a story against 3.06 h. Subagent
   cost was $1,428 (API, five-minute cache-write rate) against $1,332, which is $75.1 a story against $74.0. About 6 h of the
   142.2 h is a measuring artifact (section 10), so the sprint's own figure is 136.2 h.
2. **Most of what the s323 analysis proposed is built, and all of it reached graph by 2026-11-29T03:38Z.** Of the 98 releases
   from 0.1177.0 to 0.1281.0, 25 are pipeline-efficiency changes, 39 are consumer correctness fixes and 34 are internal to
   ai-dlc. What is not built is listed in section 5.
3. **Where a change ran on a stable engine, it worked.** Requirements' non-waiting time fell from 6.5 h to 3.7 h.
   Deploy-validate's lead work fell from 211 minutes and 1,116 calls to 50 minutes and 309 calls. The retro went from 29 spawns
   and 639 lead calls to 9 and 326. Sprint review's non-waiting time fell from 5.7 h to 3.1 h with no errored seat (34 in s323).
   The final story gate went from 137 seats to 32. Engine
   updates fell from 60 to 39 lead-active minutes a pull.
4. **Sprint 324 is not the sprint that measures the items together.** Graph installed 29 engine versions on the sprint branch
   (0.1195.0 to 0.1281.0). No step ran on an engine carrying the full set: every planning gate ran before "every gate closes
   through the gate program" arrived (0.1271.0, 2026-11-27T04:23Z). The operator ruled on 2026-11-29 that sprint 324
   is not the joint measurement sprint; the measurement is taken on a later sprint (section 9a).
5. **Four things got worse or did not engage.**
   - **Stories started late for no content reason.** Five stories were dispatched 44 to 95 hours after the first wave. For four
     of them the wave plan's own unblock condition was met within 0.4 to 2.1 hours. The lead was working gate lanes and
     nothing else dispatched them (section 6.6).
   - **The mechanisms built for operator waiting never engaged.** The standing-rulings record ships empty and was never
     created in graph. No ask proceeded on its marked recommendation. Thirty of 69 asks marked no recommendation (64% of
     ask-waiting minutes). Twenty-two asks repeated a decision already given (section 7.2).
   - **Gates cost more.** The architecture gate took 174 minutes and six adjudication passes against 52 minutes, five of them
     failing one check on the same document. Four clean stories waited about 44 hours for the lead to run their final gate.
     The lead's calls rose 31% (11,744 to 15,372), and 68% of the rise is inside gate validation (sections 6.7, 6.8, 7.1).
   - **Repairs introduced new defects** in requirements, architecture and sprint review, and each one cost another pass
     (section 7.5).
6. **The test-suite admission wall is gone without the engine's probe.** s324 had 7 real refused launches on 4 agents (21 against 139 in s323 on the same detector, which also counts source
   listings) and at most 0.8 h on the critical path, against 4.3 h in s323. The cause is graph's own change (its
   step-down on 2026-11-20 and the operator's removal of the memory constraint on 2026-11-27). The engine's capacity check
   printed `NO-PROBE` both times it ran. Setting `AI_DLC_SUITE_ADMISSION_PROBE` now would switch on a box-wide
   one-suite-at-a-time lock to fix a wait that no longer exists; it stays unset (section 7.3).
7. **The largest levers on wall clock, in order (all UPPER BOUNDS on s324, overlapping; section 8 ranks all of them):**
   dispatching a story when its predecessor's branch exists, by program (35 to 51 calendar hours; at most about 12 h
   in-session, an assumption); making the operator-wait mechanisms engage (the 68.6 h of real operator wait is the ceiling;
   52.6 h sits in 13 asks); the final story gate as a program (the 44-hour queue; part of 19.8 h of lead gate time); the
   step-closing gates adjudicating only judgment checks (about 2 h); the late steps run beside the operator's production
   decisions (up to about 3 h).
8. **Tokens: the fixed context per spawn fell 18%, and most of the saving was given back.** First-request context fell from
   37.3K to 30.6K tokens a spawn. The project block is now carried by 175 spawns instead of 804 ($131.6 to $19.9), but the
   role file embedded in every spawn's prompt since 0.1190.0 costs about $117 a sprint. Nine roles still load the skills list
   (up to $125.5). A one-hour cache for subagents would be a net loss (+$237) (section 7.4).
9. **Eighteen backlog entries owed a reading on s324.** Three meet their done condition and close (BL-1174, BL-1168,
   BL-1255). Two more read as intended (BL-804, BL-1030). The rest read partly or no effect; the pattern is that the machine
   side got cheaper and waits or volume ate it (section 5).
10. **Earlier published figures are corrected in section 11**, including the s323 report's 3.0 h bound for compaction
    recovery (the real ceiling is about 0.37 h) and its $52 forecast for the single-adjudicator final gate (measured $22).

## 3. Population, method and clock

- **Corpus.** `~/.claude/projects/-Users-n8-git-graph/`, read only. `EXTRACT_WIN_END=2026-11-29T22:00:00Z`. s324's derived
  window is 2026-11-20T04:17:36Z to 2026-11-29T21:59:58Z (`out/edges.tsv`). s323 closed at graph `a9b015557`; s324 closed at
  graph `main` `4a66b7ce2` ("finalize snapshot — sprint 324 closed", 2026-11-29T21:58:29Z), and no commit follows it on `main`.
- **What s324 was.** A carry-over variant at full validation, like s322 and s323: 18 stories planned, 1 added mid-sprint
  (5.9), 19 built, none deferred (`sprint-status.yaml` at `4a66b7ce2`). The work ran on graph branch
  `ai-dlc/carry-over/base-capital-path`, squash-merged as `53f4d670b`; the retro on `ai-dlc/retro/sprint-324`. A production
  incident on 2026-11-28 and 30 deferred acceptance criteria discharged inside deploy-validate are in the sprint.
- **Engine versions.** Graph pulled the engine 36 times as reconcile PRs (plus 13 self-update PRs) in 28 pull sessions between
  the s323 close and the s324 close. The engine in force at a moment is `.claude/.ai-dlc-version` at the sprint-branch commit
  current at that moment (`out/engine-timeline.txt`). By step: carry-over evaluation 0.1195.0, 0.1218.0 and 0.1232.0;
  requirements 0.1232.0 (the last 20 minutes on 0.1235.0); architecture and ui-direction 0.1235.0; stories 0.1235.0, with
  strategy passes 4 and 5 on 0.1241.0; implementation 0.1235.0 to 0.1277.0; sprint review 0.1277.0 then 0.1281.0;
  deploy-validate and retro 0.1281.0. Every effect in this report is attributed from the engine at that pass, never from
  graph `main`. 0.1280.0 (check 7 by script) ran in no s324 story gate.
- **Clock.** Hours are in-session time on the monotone clock (BL-1174), `extract.py` at this tree, with every instrument
  correction on. Idle time between a handoff and the next resume is excluded by operator ruling and is not a finding
  anywhere in this report. The `/ai-dlc-update` sessions are outside the 142.2 h and are reported in section 6.13.
- **Extraction controls.** The all-corrections-off chain at the fixed pin 2026-11-20T04:20:00Z, with `ROLL_CACHE_TIER=0`,
  gives a `roll.txt` `cmp`-identical to the committed
  `pipeline-efficiency-s323-complete-b261/out/roll.monotone-clock.txt` and different from `roll.default-clock.txt`. Without
  `ROLL_CACHE_TIER=0` it differs on 56 lines: the runbook's action 3 omitted that switch, added in 0.1205.0, and is corrected
  in this commit. At the new pin the default run differs from the all-off run. The reconciler's uncorrected aggregation
  reproduces the all-off `steps.csv` with 0 differences on every s319 to s324 row.
- **Dollars.** API-list-equivalent at `roll.py`'s prices. The lead ran local models (`qwen38flash` 10,547 calls, `deepseek41`
  4,825 calls) and costs $0 on the API; its token-equivalent price is the s321 hosted mix (`FALLBACK`). Subagent dollars are
  given at the one-hour and the five-minute cache-write rates. Every subagent cache write in s323 and s324 is five-minute
  tier (0 one-hour tokens), so the five-minute figure is the tiered one. Which rate is billed is not established.
- **No timing run was taken.** Every figure is read from transcripts, git history and records already on disk.
- **How the readings were taken.** Twenty-three readers, each read-only: one per pipeline step (twelve), cross-cutting
  readers for the lead's time, operator asks, tokens, tool runtime and the advisor calls, a reconciler, a timeline reader, an
  inventory of what is built, and three readers for the outcome readings owed by backlog entries. Twelve sub-readers were
  spawned by those readers. Each returned text; the texts are recovered from the readers' transcripts by
  `scripts/recover.py` and committed unedited.
- **"Upper bound".** Every saving is an UPPER BOUND on s324 unless it says measured: the hours or dollars that disappear if
  the change removes the whole measured class and nothing else grows. Rows overlap unless they say disjoint.
- **A zero is a floor.** A count of zero findings from a part is a floor on its catches.

## 4. Sprint totals, s321 to s324

| | s321 | s322 | s323 | s324 |
|---|--:|--:|--:|--:|
| Stories | 25 | 8 | 18 | 19 |
| In-session hours | 100.1 | 65.2 | 75.4 | 142.2 |
| of which lead model generating | 13.2 | 16.7 | 22.4 | 24.0 |
| of which lead tool execution | 3.1 | 3.1 | 5.6 | 8.9 |
| of which lead idle, no agent running | 5.4 | 2.7 | 2.9 | 6.9 |
| of which lead waiting on running agents (gaps under 5 min) | 27.0 | 13.2 | 15.4 | 19.2 |
| of which operator wait | 29.0 | 12.0 | 20.3 | 74.7 |
| of which long waits on agents (gaps over 5 min) | 22.5 | 17.5 | 8.9 | 8.6 |
| Hours per story | 4.0 | 8.2 | 4.2 | 7.5 |
| Hours per story without operator and long agent waits | n/a | n/a | 3.06 | 3.55 |
| API $ (subagents, five-minute cache-write rate) | n/a | n/a | 1,332 | 1,428 |
| API $ per story | n/a | n/a | 74.0 | 75.1 |
| Token-equivalent $ (lead priced at the s321 hosted mix) | 2,154 | 1,238 | 1,825 | 2,248 |
| Subagent $ at the one-hour / five-minute cache-write rate | 1,879.5 / 1,648.6 | 992.7 / 881.2 | 1,580.2 / 1,331.8 | 1,690.1 / 1,427.7 |
| Spawns (pipeline bucket) | 1,234 | 668 | 1,130 | 1,396 |
| Lead calls | 7,082 | 9,304 | 11,744 | 15,372 |
| Lead compactions (pipeline sessions) | 56 | 72 | 135 | 91 |

s321 and s322 hours, spawns and subagent dollars are the s323 report's reconciled figures; their token-equivalent dollars
are this run's `out/roll.txt`. s323 and s324 are both regenerated on today's instrument (`steps/reconcile/`). The s323
report's API dollars ($1,580) were at the one-hour rate; the row above uses the five-minute rate for both sprints. In s324
the class columns sum to the in-session hours (23.99 + 8.85 + 6.9 + 19.2 + 74.7 + 8.6 = 142.2).

### Per step, s323 and s324, reconciled

Each row is one pipeline step together with its gate; implementation is split into its build and its gates.

**s324**

| Step (with its gate) | Elapsed h | Lead own (model + tool) h | Idle, no agent running h | Lead waiting on agents under 5 min h | Operator wait h | Long agent wait h | Spawns | Subagent $ (1 h / 5 min cache write) | Lead calls | Compactions |
|---|--:|--:|--:|--:|--:|--:|--:|--:|--:|--:|
| carry-over-evaluation | 6.1 | 2.3 | 0.2 | 1.1 | 2.1 | 0.3 | 116 | 96.0 / 80.2 | 1,112 | 4 |
| requirements | 12.5 | 1.5 | 0.0 | 1.3 | 8.4 | 1.2 | 103 | 128.1 / 109.2 | 860 | 3 |
| architecture | 7.3 | 2.5 | 0.2 | 2.5 | 1.1 | 0.9 | 151 | 221.8 / 187.7 | 1,345 | 6 |
| ui-direction | 0.2 | 0.0 | 0.0 | 0.0 | 0.0 | 0.1 | 1 | 1.7 / 1.5 | 25 | 1 |
| stories-test-strategy | 22.0 | 6.1 | 0.7 | 3.0 | 11.7 | 0.6 | 488 | 496.3 / 412.8 | 2,834 | 28 |
| implementation build | 13.1 | 4.7 | 1.0 | 3.5 | 2.9 | 1.2 | 154 | 317.3 / 271.3 | 1,968 | 9 |
| implementation gates | 50.5 | 10.6 | 2.4 | 6.7 | 27.8 | 2.9 | 232 | 241.3 / 206.4 | 4,928 | 30 |
| sprint-review | 8.9 | 0.5 | 0.3 | 0.5 | 7.2 | 0.4 | 115 | 121.6 / 101.6 | 265 | 0 |
| deploy-validate | 6.2 | 0.5 | 0.5 | 0.2 | 4.5 | 0.4 | 10 | 35.4 / 31.0 | 590 | 3 |
| retro | 9.6 | 1.1 | 0.6 | 0.1 | 7.5 | 0.3 | 9 | 9.6 / 8.4 | 396 | 2 |
| route/handoff/pre-step | 5.9 | 2.9 | 1.0 | 0.2 | 1.4 | 0.3 | 16 | 19.4 / 16.2 | 1,049 | 5 |
| other steps | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 1 | 1.7 / 1.3 | 0 | 0 |
| TOTAL | 142.2 | 32.8 | 6.9 | 19.2 | 74.7 | 8.6 | 1,396 | 1,690.1 / 1,427.7 | 15,372 | 91 |

**s323, regenerated on the same instrument**

| Step (with its gate) | Elapsed h | Lead own (model + tool) h | Idle, no agent running h | Lead waiting on agents under 5 min h | Operator wait h | Long agent wait h | Spawns | Subagent $ (1 h / 5 min cache write) | Lead calls | Compactions |
|---|--:|--:|--:|--:|--:|--:|--:|--:|--:|--:|
| carry-over-evaluation | 8.4 | 2.0 | 0.2 | 1.9 | 3.1 | 1.2 | 88 | 166.1 / 143.2 | 811 | 8 |
| requirements | 16.9 | 2.9 | 0.3 | 1.6 | 10.0 | 2.1 | 180 | 231.2 / 195.3 | 1,182 | 13 |
| architecture | 5.2 | 2.2 | 0.3 | 1.2 | 0.0 | 1.4 | 67 | 130.0 / 112.1 | 1,032 | 13 |
| ui-direction | 0.1 | 0.0 | 0.0 | 0.1 | 0.0 | 0.0 | 1 | 1.3 / 1.1 | 25 | 0 |
| stories-test-strategy | 9.1 | 3.3 | 0.4 | 3.6 | 0.0 | 1.9 | 264 | 348.3 / 291.2 | 1,598 | 19 |
| implementation build | 5.8 | 2.7 | 0.1 | 1.5 | 1.6 | 0.0 | 118 | 240.1 / 203.3 | 1,183 | 12 |
| implementation gates | 10.5 | 6.9 | 0.1 | 2.6 | 0.3 | 0.5 | 200 | 202.4 / 169.0 | 2,876 | 42 |
| sprint-review | 9.9 | 2.5 | 0.3 | 1.9 | 4.2 | 1.0 | 167 | 214.7 / 178.5 | 957 | 11 |
| deploy-validate | 5.0 | 2.3 | 0.8 | 0.6 | 1.0 | 0.3 | 13 | 19.9 / 16.2 | 1,170 | 9 |
| retro | 3.2 | 2.1 | 0.3 | 0.3 | 0.2 | 0.2 | 29 | 23.7 / 19.8 | 643 | 8 |
| route/handoff/pre-step | 1.3 | 0.9 | 0.2 | 0.0 | 0.0 | 0.2 | 1 | 1.1 / 0.9 | 267 | 0 |
| other steps | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 2 | 1.4 / 1.2 | 0 | 0 |
| TOTAL | 75.4 | 28.0 | 2.9 | 15.4 | 20.3 | 8.9 | 1,130 | 1,580.2 / 1,331.8 | 11,744 | 135 |

Source: `steps/reconcile/` (`tables.py` over `units.jsonl`), findings in `findings/reconcile.md`. Known mislabels inside
these rows, none corrected in the table: s324's retro row holds the 6.04 h handoff gap of section 10 (the retro itself is
3.35 h, section 6.11); its deploy-validate row holds a 1.14 h update session (the step is 5.0 h); 11 requirements
elicitation spawns ($18.95) sit under route/handoff/pre-step; 54 stories-family spawns ($73.9) and 75 minutes of
sprint-review lead work sit under implementation; the s323 deploy-validate and retro rows differ from the s323 report by
0.5 h (defect 1 of section 10).

Planning (carry-over, requirements, architecture, ui-direction, stories) is 39.6 h in s323 and 48.1 h in s324; without
operator wait it is 26.5 h and 24.8 h.

## 5. Did each earlier optimization work?

"Built" was checked against shipping code under `core/` (the file was opened), not against a `LANDED` line. "Installed"
means the release carrying the change was on graph's sprint branch when the part ran. The full per-change table, about 190
work items across 23 entries, is `findings/inventory.md`; its per-entry counts were consolidated by hand and are
approximate. The outcome readings are `findings/outcome-a.md`, `outcome-b.md` and `outcome-c.md`.

### Worked

| Change | Entry | Installed for the part | s324 measured, against s323 unless stated |
|---|---|---|---|
| Requirements reshaped: brief and impact document out of the reviewed subject, bookkeeping scripted | BL-1175 (0.1192.0) | yes (0.1232.0) | Non-ask wall 6.52 h to 3.66 h; compactions 11 to 2; bookkeeping spawns 19 to 4; shards a round 15 to 10. Different content (5 carry-over items against 18 stories) |
| Carry-over: one final pass scoped by diff, join of pass-1 findings to repairs | BL-1175 (0.1192.0, 0.1218.0) | yes | Final pass 2 spawns and $3.5 against 19 spawns and $28.1; step 8.08 h to 2.93 h and $166.1 to $96.0 on a smaller scope (5 items against 11 plus 262 unscoped) |
| Architecture close and pre-gate record check as scripts | BL-1175 (0.1192.0) | yes (0.1235.0) | Close 11 s against about 27 min; s323's three record-format gate FAILs did not recur; recovery and re-reads 0.41 h to 0.13 h |
| Sprint review: seat join by script, one adversary pass per composed tree | BL-1189 (0.1194.0) | yes | Non-ask elapsed 5.7 h to 3.1 h; party round 16 min, 100 seats, 0 errored (41 + 19 min, 34 errored); $163.0 against $214.7 |
| Deploy-validate scripted spine | BL-1189 (0.1194.0) | yes (0.1281.0) | Lead active 211 min and 1,116 calls to 50 min and 309 calls; merge record 1 attempt against 3; the visual confirmation no longer waits on the operator (15.1 min in s323) |
| Retro cuts: analyst drafting, adjudicators, next-inputs bundle | BL-1189 (0.1194.0) | yes (0.1281.0) | Spawns 29 to 9; lead calls 639 to 326; subagent $23.65 to $9.61; document 147.8 KB to 17.5 KB. Wall rose (see Partly) |
| Final story gate as script arms plus one adjudicator | BL-1186 (0.1189.0, 0.1199.0) | yes | Seats 137 to 32; $71.1 to $48.8 |
| Resume pre-flight script; fresh-start path in its own file | BL-819 (0.1194.0) | yes | Resume 32 calls to 16; `route.md` bytes read a start 39 KB to 15 KB |
| Engine update as one driver | BL-1190 (0.1191.0) | from the fourth pull | Lead active a pull 60 to 39 min; compactions a session 2.0 to 0.32; asks a PR 1.15 to 0.53 |
| Cheaper `validate-spawn-ledger.sh` | BL-1168 (0.1168.0) | yes | 35.0 s a call (s322) to 7.0 s over 69 calls. Done condition met; closes |
| Replay refusal without a re-dispatch | BL-804 (0.949.0) | yes | 24 refusals, 0 re-dispatches (baseline 1 in 5). Reads as intended; cannot land this batch (no `Step:` line filed) |
| Zero-seat gate-1 skip after a gate-3 rework | BL-1030 (0.1137.0, 0.1168.0) | yes | 0 of 10 seats ran over a records-only delta; the skip fired on the one case offered |
| Role keys: project block omitted, tools disallowed | BL-1187 (0.1188.0, 0.1195.0) | yes | Project block carried by 175 spawns against 804 ($131.6 to $19.9); first request 37.3K to 30.6K tokens |
| Dead agents noticed; cap-rejected spawns held | BL-975, BL-515 | yes | Deaths 44 to 2 (both resumed inside a minute); cap rejections 10 to 0 |
| Measuring clock | BL-1174 | n/a | The old clock would have published s324 at 224.5 h; the monotone clock reads 142.2 h with identical tokens and dollars. Done condition met; closes |

### Partly

| Change | Entry | s324 measured |
|---|---|---|
| Retro as scripts, about 60 to 75 min of wall forecast | BL-1189 | 201.2 min against 161.6. 87.9 min is operator wait; 113.3 min without it. `retro-open.sh` raised a false HARD_BLOCK (21.4 min); one validator reported one escalation a run (44.6 min) |
| Late steps as a group | BL-1189 | Lead calls 2,770 to 1,251; subagent $214.5 to $141.0; operator wait inside the steps 5.45 h to 12.4 h. The integration script exited 2 silently on a clean suite: 20 runs in s324, 17 of them with `--suite`; none of the 17 has a `RESULT PASS` on record, and 2 of the 3 runs without `--suite` passed |
| Gates 1 and 2 dispatched together | BL-1186 | One wave for 9 of 19 stories. For 9 more the dispatch guard refused the QA brief and QA started 21.7 min late |
| Pre-reviewer before gate 1 | BL-1166 | Gate-1 passes a story 2.50 (s322) to 1.84; 0.09 of the fall is attributable |
| Lead push | BL-1167 | Median hook-running push 163 s to 81 s; 35 such pushes against 8, total 1.10 h. All lead pushes: 127 calls and 1.44 h against 71 and 0.47 h |
| Serial remediator join | BL-541 item 3 | Wakes a repair record 2.1 to 1.4; cap returns 0 of 18; 45 of 93 joins still plain |
| Join-refusal resumes | BL-974 | 13 (s321) to 7; the target of 2 is not met |
| Lead paperwork discards | BL-512 | Lead-caused discards 0 of 42; discards a verdict not lower (0.405) |
| Idle lead wakes | BL-538 | 37% to 24% of wakes (174 of 737); sharded rounds 62 to 8; single adversaries 6 to 29, serial remediators 19 to 31 |
| One program per gate | BL-819 (0.1194.0; close-through 0.1270.0) | Built; compactions in step-closing gates 23 to 9 and gate-file reads 200 to 94. Lead minutes did not fall (247 to 259); adjudication wall 55.7 to 178.8 min |

### No effect, or worse

| Change | Entry | s324 measured |
|---|---|---|
| Standing-rulings record; proceeding on a marked recommendation; dispatch, then ask | BL-972 (0.1092.0, 0.1171.0, 0.1194.0) | Installed all sprint. The record was never created in graph (0 uses, 0 proposals). 0 pending-decision blocks. 1 of 69 asks had a dispatch beside it (1.4% against the 9.5% bar) |
| Lead hours and calls | BL-819 | Calls 11,744 to 15,372 (652 to 809 a story). Shell look-ups 1,096 to 2,635 calls (1.9 h to 4.8 h); stop-hook forced continuations 69 to 121; snapshot calls 960 to 1,171 |
| Compaction recovery re-reads only the needed section | BL-819 (0.1205.0) | Calls to the first productive action 5.2 to 5.9 |
| Planning's fixed charge | BL-1175 | 47.3 h elapsed on the all-off instrument against about 40 h; without operator wait 24.4 h, the lowest of four sprints; subagent $ a story $40.6 against $41.2 |
| Stories step | BL-1175 | $496 (in label; $570 with the spawns filed under implementation) against $348; four named failures (section 6.5) |
| Evidence sections; QA class sweep | BL-397, BL-846 | Implementation plus its gates, token-equivalent a story: $30.4 to $45.0. BL-397's QA reject count is 0 by construction (0.1199.0 removed the reject) |
| Wave plan by content dependency only | BL-1186 (0.1189.0) | The plan obeyed it; execution did not (section 6.6) |
| Step files shrunk | BL-819, BL-1189, BL-1175 | They grew: `deploy-validate.md` 46.5 to 51.7 KB, `implementation.md` 52.7 to 56.9 KB, `carry-over-evaluation.md` 17.8 to 22.3 KB, `sprint-review.md` 10.2 to 13.0 KB |
| Update flow at sprint level | BL-1190 | Lead active 8.12 h to 18.68 h, because update sessions grew from 8 to 33 |

### Not measurable on s324

| Change | Entry | Why |
|---|---|---|
| Admission capacity check, single-flight queue, refusal escalation | BL-1186 items 1 to 3 (0.1189.0) | Inert without a declared probe; graph declares none. The wall went away for another reason (section 7.3) |
| Check 7 and 19m as scripts | BL-1186 (0.1280.0, 0.1281.0) | Installed 2026-11-29T03:38Z, after the last story gate |
| Adversarial-convergence validator in process | BL-1175 (0.1279.0) | No convergence check ran after install |
| Full shard map on a later pass; remediator changes | BL-1005, BL-716, BL-508 | Planning ran before 0.1246.0, 0.1261.0 and 0.1272.0; their own text waits for s325 |
| Fix-forward push and merge are not asks | BL-972 | No fix-forward PR happened |
| Push-suite deletions | BL-583 | Below the resolution of a sprint reading |
| `ledger-reverify` shards | BL-1255 | Not a graph subject: shard a's loaded cost fell 555 s to 109 s; no move gains. Closes on its second branch |

### Decided in the s323 report and not built

- Gate-3 checks 19, 5 and 22 as scripts (16, 2c, 4, 7 and 19m are built; 3, 8 and 10 were withdrawn by operator ruling).
  Operator ruling after this report was written: Check 19 is dropped from gate 3 and from the bug-investigation gate,
  so the build covers checks 5 and 22.
- One adjudicator for judgment checks only: `gates/planning.arms` still sends 1, 2, 3, 4, 7, 16, 1c, 20, 27 and 29.
- Validators run as the producing step's last action; `gate_types` per consumer extension check.
- Consumer extension checks as rows the gate program decides (`gate_run.py:371` gives each a pending `lead` row).
- The shell-read look-up (7.1f) and the stop-hook forced continuations (7.1g).
- Step files reduced to their judgments (deploy-validate, carry-over, implementation).
- The dev's handoff check as an enforced last action: prose only at `dev.md:350`; it was the last call in 19 of 41 seats.
- `bug-investigation.md:122` still writes a fixed adversarial path that overwrites the previous file.
- `validate-locked-anchor.sh` still exits 0 on "EXAMINED NOTHING".
- The sprint-review pre-staging rule move (0 executed uses in s324).

Two inventory rows were wrong and are corrected here from the code: carry-over's "operator-scoped items only" is built
(`carry-over-evaluation.md:36-38`; the inventory searched for words the step file does not use), and the two stories stall
guards are built (`wait-for-deliverable.sh:1148-1158` and `:2682`), untested because neither stall recurred.

## 6. The pipeline, step by step

The steps are taken in the order a sprint runs them. Each section gives the engine the step ran on, its cost against s323,
what the built changes did, the defects found, the opportunities (UPPER BOUNDS on s324), and the reader whose full text and
part-by-part tables it summarizes. Item numbers such as "1a" refer to the action plan of section 8.

### 6.1 Route and session start

Step files: `route.md`, `route-fresh-start.md`

- **Ran on:** every engine from 0.1195.0 to 0.1281.0 (15 pipeline sessions: 1 fresh start and 14 resumes). `route.md` fell
  from 53,509 B to 15,620 B when the fresh-start path moved to `route-fresh-start.md` (36,398 B) in 0.1194.0.
- **Cost:** a resume takes a median 16 lead calls against 32, and 3.6 minutes to the first step-file read against 3.8.
  `route.md` bytes read at a start fell from 39 KB to 15 KB. `resume-preflight.sh` ran 16 times at about 1 s each.
- **What ate the saving:** `check-owed-derivations.sh` took 24.3 of the 54.0 non-operator start minutes: 37 calls at a
  median 52 s (12 s in s323), 8 of them at the 120 s ceiling, printing the same result each time (84 INFO lines, 0 OPEN).
  One reader finds no call after 0.1241.0; whether a release fixed it is not established (item 6d).
- **Opportunity:** run it once, in the background, or print counts only: about 0.4 h a sprint.
- Reader: `findings/step-route.md`.

### 6.2 Carry-over evaluation

Step files: `carry-over-evaluation.md`

- **Ran on:** 0.1195.0 (first session), 0.1218.0 and 0.1232.0, across three lead sessions with two operator-typed handoffs.
  Every change the s323 report decided for the step is in 0.1192.0 and was installed throughout.
- **Cost:** evaluation 2.93 h against 8.08 h; 116 spawns and $96.0 / $80.2 against 88 and $166.1 / $143.2. The scope was
  smaller (5 operator items from a 26 KB draft, against 11 items plus 262 unscoped from a 135 KB draft), so this is not a
  clean before and after.
- **What worked:** the final pass cost 2 spawns and $3.5 where s323's passes 2 and 3 cost 19 spawns and $28.1. The analyst
  evaluated only the operator-confirmed items (`carry-over-evaluation.md:36-38`), the join waited for completion, and live
  reads went out with the party round.
- **What did not:** the gate took 3.14 h against 0.32 h. A Check 33 HARD_BLOCK held the opening planning gate for 127
  minutes of operator wait; it was a false positive on the carry-over variant, fixed in 0.1238.0 and not yet re-observed.
  The graph lead hand-patched engine files installed in graph to get past it. A final pass stamped MET with open MAJOR
  findings was refused by Check 24 (14.5 lead minutes), because `carry-over-evaluation.md:224-241` says only a non-MET pass
  is repaired (item 8d). The review rounds grew the document from 26 KB to 134 KB; party, elicitation and pass 1 carry about
  85% of the dollars. The step file grew from 17.8 KB to 22.3 KB.
- **Caught:** party 178 findings (94 MAJOR), elicitation 70 (38 MAJOR, about 20 substantive), pass 1 22 (14 MAJOR, 3
  substantive), pass 2 5 (both MAJOR on repair-written text). The dev seat ($2.6) raised 2 unique MAJOR of 14.
- **Opportunities:** a trial of one unsharded adversary in place of the sharded pass 1 (about $15 and 20 minutes; a single
  reader may find less); seven round dispatchers at $5.6 (item 8f).
- Reader: `findings/step-carryover.md`.

### 6.3 Requirements

Step files: `requirements.md`, `research-requirements.md`, `discovery.md`

- **Ran on:** 0.1232.0 (the last 20 minutes on 0.1235.0), in full form. The carry-over variant has no requirements gate
  since 0.1218.0; `research-requirements.md` did not run, and `discovery.md` was read only for the authoring text
  `requirements.md` borrows from it.
- **Cost:** 11.95 h elapsed, of which 8.29 h is operator wait; non-ask wall 3.66 h against 6.52 h; lead active 2.67 h
  against 4.43 h; compactions 2 against 11; corrected spawns 114 and $147 against 181 and $229 (one-hour rate).
- **What worked:** the reviewed subject is the SPEC and the PRD only (10 shards a round against 15 to 16); bookkeeping
  spawns 4 against 19; serial tails about 95 minutes against about 226; post-convergence MINORs were recorded, not repaired.
- **What did not:** one ask waited 489 minutes overnight for a question a single grep answers (which code path an option
  reaches); the premise rule at `requirements.md:232-236` and the decision form at `:264-271` do not cover it (item 8e). A
  lead-written repair brief overrode render-before-mark, the SPEC moved after the record sealed, and Check 24 failed (about
  20 minutes, a third session). The SPEC was rendered four times (22 minutes, $6.85).
- **Caught:** 7 CRITICAL, 79 MAJOR, 99 MINOR; no round was empty. One pass-1 CRITICAL was introduced by the elicitation
  repair. Two of the seven CRITICALs are mechanical classes a precheck could find (an answered-versus-open join).
- **Opportunities:** option reach in the decision form (up to 8.1 h of operator wait, operator-dependent); the repair brief
  generated with its render clause; the SPEC render as a script; the dispatchers dropped (about $8); pass 2 narrowed to the
  parts the pass-1 repair touched (up to $5.1).
- Reader: `findings/step-requirements.md`.

### 6.4 Architecture and ui-direction

Step files: `architecture.md`, `ui-direction.md`

- **Ran on:** 0.1235.0 for the whole of both steps (`architecture.md` is 22,171 B there, 34% of it judgment prose for the
  architect seat), with every batch 261 release installed and none of them installed for
  s323. This is the cleanest before and after in the planning steps.
- **Cost:** architecture with its gate 7.29 h against 5.2 h; $221.8 / $187.7 against $130.0 / $112.1. The subject was
  larger: a 155 KB document against 109 KB, 157 party findings against 121.
- **What worked:** `architecture-close.sh` took 11 s against about 27 minutes for the hand close; `architecture-prenonce.sh`
  ran three times and passed; s323's three record-format gate FAILs did not recur; compaction recovery and step re-reads
  fell from 0.41 h to 0.13 h; compactions 13 to 6.
- **What did not:** the gate took 174 minutes and six adjudication passes against 52 minutes. Five passes failed Check 29,
  which in a carry-over sprint grades the requirements `SPEC.md` here, because requirements has no gate of its own. The
  graders applied different criteria, and the repairs between passes introduced new defects. The cost is 123 lead minutes
  and a 46-minute ask; the spawns were $18.7. The review cycle needed four adversarial passes of seven shards against two
  of five, and stopped at the pass cap with two repair-introduced CRITICALs. The brief generator put the wrong skill into
  six elicitation briefs (fixed in 0.1240.0, after the step). All four operator asks took the marked recommendation (66.9
  minutes of waiting) and none used a pending-decision block.
- **`ui-direction.md`:** one seat, 8.4 minutes, $1.7; its mockup file caught a real implementation FAIL (Check 9, story
  5.3). It earns its place.
- **Opportunities:** a Check 29 shape lint as the SPEC author's last action and a fixed rubric (item 4e); re-adjudicating
  only the failed check (item 4b).
- Reader: `findings/step-architecture.md`.

### 6.5 Stories and test strategy

Step files: `stories-test-strategy.md`

- **Ran on:** 0.1235.0; strategy passes 4 and 5 on 0.1241.0. `stories-test-strategy.md` ran in full: 18 stories and 189 acceptance criteria
  authored by five epic seats, and story 5.9 added mid-sprint.
- **Cost:** 22.0 h elapsed, of which 11.7 h is operator wait; 488 spawns and $496.3 in the label, 542 and $570 with the
  spawns the instrument filed under implementation, against 264 and $348.3. Per story $26 to $30 against $19.35.
- **What worked:** strategy ids and rows from `strategy-rows.sh`, the authoring self-check, the Kind enforcement, the brief
  generator for the adversarial rounds and per-round commits were all installed and behaved as built. None was the source
  of the extra cost. Neither s323 stall recurred; the two guards never fired, so they are untested.
- **Four failures carried the excess:**
  1. The party seats were spawned with pointer prompts; the join refused the round after its repair had run, so the repair
     was discarded and all 76 seats were re-run (about $49.9 and 24 minutes). `gen-round-briefs.sh` has no party mode, and
     the dispatch guard does not deny a seat with no shard line (item 8a).
  2. The stories review ran five passes. The 25%-rewrite rule did not force any of them: pass 2 read 8 blocking under
     the rule (graph `cd7dd412d`), and the Q6 build session (ai-dlc-77) reran the shipping merge with the rule off on a
     clone and read 6, still over the exit limit of 3 (its run, not repeated here). Pass 3 was met; passes 4 and 5 ran
     because the operator ruled to re-open after a met verdict (graph `ac08225ae`). The stories reader's $48.7 for
     "passes forced by the rule" is therefore not a cost of the rule (`findings/step-stories.md` is kept unedited). A shard
     the full-map dispatch had put in the held directory carried a real production-defect CRITICAL (graph `e371e9c0d`;
     item 8c).
  3. The strategy needed five passes, about $100 against $28; its ids are ordinal and drifted (three later re-bind fixes).
  4. The late story 5.9 cost about $44 and reopened the strategy.
- **A new stall:** lane records written under `rounds/` were refused by the ledger's file set, the lane join could not run,
  and the resulting ask waited about 7.5 h overnight. Fixed in 0.1240.0, after the step.
- **Caught:** elicitation 3 CRITICAL and 38 MAJOR; pass 1 3 CRITICAL and 23 MAJOR; pass 2 10 MAJOR. The elicitation round
  was productive again, against the s323 proposal to merge it.
- Reader: `findings/step-stories.md`.

### 6.6 Implementation build

Step files: `implementation.md`, `_dispatch-protocol.md`

- **Ran on:** 0.1235.0 to 0.1277.0. Every build-side item of BL-1186 that was meant to ship is in 0.1189.0 or 0.1199.0 and
  was installed.
- **Cost:** 13.1 h against 5.8 h in the build label; 154 spawns and $317.3 against 118 and $240.1; $16.7 a story against
  $13.3; lead calls 104 a story against 66.
- **The late starts.** The 13-wide first wave went out in one message at 2026-11-24T21:24Z, as the wave plan said. Then:

  | Story | Dispatched | Late by | Why |
  |---|---|--:|---|
  | 1.2 | 11-26 17:36Z | 44.2 h | Its unblock condition (the tip of 1.1) held from about 21:50Z on 11-24; nothing dispatched it |
  | 2.2 | 11-26 17:36Z | 44.2 h | Needed only the tip of 2.1, which existed at 21:56Z on 11-24 |
  | 1.3 | 11-27 02:18Z | 52.9 h | The stories step wrote "serial chain: 1.3, 3.2, 5.1", an ordering edge the lead read as a dependency |
  | 3.2 | 11-27 22:58Z | 73.6 h | Behind 1.3 under the same chain, then live reads and an operator decision |
  | 1.4 | 11-28 20:05Z | 94.7 h | External: the operator's own action after a deploy |

  The rule in `_dispatch-protocol.md:205-232` (a successor goes on its predecessor's tip) was written into the plan and
  not executed: the lead put gate lanes first, and the advisor's recorded advice was to dispatch the held stories before
  them. Dispatching on the predecessor's tip ends the step at about 63 hours of calendar span against 98.6: an upper bound
  of 35 to 51 calendar hours, of which the in-session share is at most about 12 h (scaled by span, an assumption).
- **Other findings:** five held worktrees failed `check-stories` on a planning copy that still read draft, and four stories
  merged together after the lead synced them by hand (item 1c). "The dev runs the handoff check last" is prose at
  `dev.md:350`; it was the last call in 19 of 41 dev seats. `implementation.md` grew from 52,676 B to 56,858 B despite the
  dead-section cut. The capacity check at `implementation.md:130` printed `NO-PROBE` twice (section 7.3).
- Reader: `findings/step-impl-build.md`.

### 6.7 Implementation gates

Step files: `implementation.md`

- **Ran on:** 0.1235.0 to 0.1277.0. Gate 3 as script arms and one adjudicator, gates 1 and 2 together, and the handoff
  refusals of `implementation.md:502-546` were installed. 0.1280.0 arrived after the last story gate.
- **Cost:** 50.5 h elapsed in the label, of which 27.8 h is operator wait and 10.6 h the lead's own work across 4,928
  calls (10.5 h, 0.3 h, 6.9 h and 2,876 calls in s323). The label also holds the authoring of story 5.9.
- **What worked:** gate-3 seats 137 to 32 and $71.1 to $48.8; the QA admission wait 340 to 82 seat-minutes (the worst seat
  277 to 9 minutes), from graph's own change and not the engine's (section 7.3); the handoff validator's four WARN classes went from 46 lines in s323's plans to 0.
- **What did not:**
  - Gates 1 and 2 went out in one wave for 9 of 19 stories. For 9 more the dispatch guard
    (`ai-dlc-dispatch-guard.sh:1610`) read the whole text after the first space of the brief's `shard:` line as the story
    key and refused the QA brief; QA started 21.7 minutes late on each (item 3a).
  - Passes a story rose: gate 1 1.72 to 1.84, gate 2 1.56 to 2.26. Evidence and bookkeeping findings are still 60% of
    first-pass findings.
  - Four stories that were clean at 23:14Z on 11-24 (1-1, 2-1, 5-1, 5-6) waited about 44 hours for gate 3. The median
    wait from first-pass end to gate-3 start was 168 minutes against 60. Gate 3 starts when the lead reaches it (item 3c).
  - Check 22 re-judged one standing waived violation in 20 of 28 passes; 8 of the 10 gate-3 FAIL rows were script exits
    the seat re-ran (item 3b).
- **Caught:** Check 9 at story 5-3 produced the first gate-3 catch that changed shipped code in four sprints.
- **Correction:** the s323 report forecast an adjudicator seat at about $0.5 and a $52 saving; a seat costs about $1.5 and
  the saving is about $22.
- Reader: `findings/step-impl-gates.md`.

### 6.8 Gate validation as a procedure

Step files: `gate-validation.md`, `_gate-procedures.md`

- **Ran on:** carry-over and requirements gates 0.1232.0; architecture and the first stories nonce 0.1235.0; later stories
  nonces 0.1241.0 and 0.1273.0; sprint review and retro 0.1281.0. The gate program (`gate-run.sh` with `gates/*.arms`)
  shipped in 0.1194.0 and was installed for all of s324; closing through it with no hand path (0.1270.0) arrived after
  every planning gate.
- **Cost, step-closing gates only:** lead-active 259 minutes against 247; compactions 9 against 23; reads of
  `gate-validation.md` 94 (954 KB) against 200 (2,967 KB); adjudication wall 178.8 minutes against 55.7 over 14 nonces
  against 8; adjudicators 42 spawns and $27.4 against 31 and $20.7 (a floor). The file is still 249,710 B.
- **Not built:** the adjudicator worklist still holds 8 to 11 checks a gate (`gates/planning.arms` 1, 2, 3, 4, 7, 16, 1c,
  20, 27, 29), although `_gate-procedures.md` and the s323 decision name only the judgment checks. Validators still run as
  the gate, not as the producing step's last action.
- **Defects:** the gate program refused 6 of 8 closes because the lead had not recorded rows for consumer extension checks
  that did not apply (about 20 minutes; item 4c). A hook demanded an advisor call before the gate program 11 times (13.9
  minutes). Those touchpoints have named catches (section 7.6), so the hook stays; whether one of its arms now guards an
  action only the program takes is a reading (item 4d). The architecture gate re-adjudicated
  every unchanged check five more times (about 10 spawns, $6.9; item 4b). The sprint-review gate's verdict-grammar script
  ran 0 times, because `gates/sprint-review.arms` lists its check as judgment. `validate-locked-anchor.sh` still exits 0 on
  "EXAMINED NOTHING".
- **Catches:** 11 FAIL and 1 FAIL_WAIVED in s324 against 2 in s323. In 33 verdict files across s321 to s324, checks 4, 7,
  1c, 20, 27, 33, 5, 8, 9 and core-layer never returned anything but PASS (a floor), and 172 of 309 rows cite a script's
  output.
- **The smallest gate that keeps every shipped-artifact catch:** one program holding every script arm; one shard for
  checks 3, 3a, 27, 29 and core-layer, re-dispatched only for a FAIL; nothing for the lead to record.
- Reader: `findings/step-gate-validation.md`.

### 6.9 Sprint review

Step files: `sprint-review.md`

- **Ran on:** 0.1277.0 until 2026-11-29T03:38Z, then 0.1281.0. Every 0.1194.0 change was installed. `sprint-review.md`
  grew from 10,167 B to 12,988 B in that release.
- **Cost:** 10.3 h in the reader's window, of which 7.18 h is one ask at the gate; 3.1 h without it against 5.7 h. 140
  spawns and $163.0 / $138.4 against 167 and $214.7 / $178.5. Compactions 1 against 11.
- **What worked:** the party round ran 100 seats in 16 minutes with none errored (130 seats, 34 errored, 41 plus 19
  minutes in s323); seat dollars a story $5.1 against $7.8. One adversary pass per composed tree gave two passes against
  three, and pass 2 earned its place: it found a CRITICAL the pass-1 fix had introduced.
- **What did not:**
  - `sprint-integration-check.sh` exits 2 silently on a clean suite: 20 runs in s324, 17 of them with `--suite`. None of the 17 has a `RESULT PASS` on
    record: 3 ran in the foreground (1 `RESULT FAIL`, 1 errored, 1 with no result line) and 14 in the background,
    where the lead later read `SCRIPT_EXIT=2` eight times, four of them beside `suite_exit: 0` in the same read.
    2 of the 3 runs without `--suite` printed `RESULT PASS`
    (`docs/analysis/pipeline-efficiency-s324-outcomes-b273/scripts/sic_runs.py`).
    Another owner's fix shipped this batch in 0.1282.0; BL-1189 stays open at PARTIAL.
  - `check-sprint-review-verdicts.sh` was never run; nothing forces it, and its check then failed at adjudication.
  - The rule that sends non-scope decisions to the deploy-validate list (`sprint-review.md:21-25`) does not cover the gate:
    a waiver ask for graph's own Check 915 waited 7.18 h with no marked recommendation, and mechanical repairs for three
    other checks waited behind it (item 2d).
  - Three of the four clusters fixed in review were integration breakages a per-merge check could have flagged 0.7 to 3.9
    days earlier (a story merge that reverted another story's edits; an overlay swallowing sprint tests; a lost owner).
- **Caught:** 116 findings, 20 MAJOR in 10 clusters, all fixed; sole-source MAJOR: architect 4, test architect 2. One
  sprint only; no role is cut on it. The server fix's review ran 0.9 minutes and approved the change that carried the
  CRITICAL.
- Reader: `findings/step-review.md`.

### 6.10 Deploy-validate

Step files: `deploy-validate.md`

- **Ran on:** 0.1281.0 throughout, 2026-11-29T13:38Z to 18:38Z: 5.0 h. The table's 6.2 h includes a mislabelled update
  session.
- **Cost:** lead active 50 minutes and 309 calls against 211 and 1,116; 10 spawns and $35.4 / $31.0 against 13 and $19.9.
  Where the 5.0 h went: operator replies 131 minutes, commands and seats the lead had started 95, seat reports 26, the
  lead working 56. The instrument books the second of those as operator wait.
- **What worked:** the scripted spine (`deploy-validate-run.sh`: precheck, record-merge, freshness, smoke, pvc); the visual
  confirmation merged into the browser smoke run; the quiet-window rule, which correctly did not pass a function with no
  activity.
- **What did not:** none of the eight checkpoint decisions carried a recommended option, though `deploy-validate.md:583-587`
  requires one, and four needed a second round of explanation (up to 48 minutes; item 5e). The three read-only checks ran
  one after another in 63 minutes, and the first seat got 5 of 18 stories (item 5d). The smoke recorder wrote a retry
  within a run as a persistent failure, twice (another owner fixes it this batch). The lead's pushes took 69 to 112 s; one
  86 s fixture step sets the floor, and two of three pushes failed on a check that had its answer 20 s in.
  `deploy-validate.md` grew from 46,451 B to 51,690 B and was read 24 times.
- **Caught:** a CDK deploy of three authorised stacks bumped the auto-scaling launch template to an unreviewed machine
  image while the diff read "no differences"; a pre-existing defect in persisting sweep transactions; an ordering deviation.
  No catch in four sprints: the freshness check, the pre-staging audit, the visual check.
- **A risk on graph's side:** graph's 32 KB deploy extension was read 0 times in s323 and s324 (15 reads in s322). It marks
  a deployed-ranges gate as non-skippable for a rebalancer deploy, and s324 rolled both rebalancers. Part of the lead time
  saved since s322 is therefore gates that did not run. Whether a later check noticed is not established (item 5f).
- **Opportunities:** the retro beside the decision loop (up to 1.4 h; item 5c); the read-only checks in one block (25 to 45
  minutes); a decision shape check (up to 48 minutes); the push staged during the approval wait (up to 8 minutes).
- Reader: `findings/step-deploy.md`.

### 6.11 Retro

Step files: `retro.md`

- **Ran on:** 0.1281.0, 2026-11-29T18:38:46Z to 21:59:58Z: 201.2 minutes. This is the first retro on an engine that carries
  the s323 report's retro decisions (0.1194.0).
- **Cost:** 201.2 minutes against 161.6; 87.9 minutes of it operator wait (0.9 in s323); 113.3 minutes without; lead calls
  326 against 639; compactions 2 against 7; spawns 9 against 29; subagent $9.61 / $8.43 against $23.65 / $19.85; the
  document 17.5 KB against 147.8 KB. The forecast of 60 to 75 minutes was not met.
- **Why:**
  - `retro-open.sh` raised a false HARD_BLOCK (21.4 minutes, 18.4 of them operator). Its checkouts at lines 30 and 32 have
    no clean-tree guard and no stop on failure; a dirty tracked file made both fail, the carry at lines 106 to 111 then
    cherry-picked onto the sprint branch itself, the pick was empty, and the script reported a conflict. After the lead
    committed the file and replayed the carry, all 35 commits applied (item 5a).
  - The escalation-resolution check reported one unresolved escalation a run: seven runs, 44.6 minutes (item 5b).
  - The gate adjudicator, reduced to one, ran four passes (23.4 minutes).
  - The operator commentary pause held the close for 56.8 minutes and was answered "no comments".
  - The lead was `deepseek41` (17.5 s of thinking a call against 12.1 s), so calls fell 49% and thinking time 26%.
- **The step file:** `retro.md` was read 15 times with no denied read, against 33 reads and 9 denials in s323.
- **Readers of its output:** process improvements filed and the next-sprint prompt were read by the next session; the
  reader's full list is in its text.
- Reader: `findings/step-retro.md`.

### 6.12 Handoff, recovery and snapshot duties

Step files: `handoff.md`

- **Handoff:** 13 handoffs, 144.1 minutes, 29.5 calls each (4 handoffs and 35.8 minutes in s323). `handoff.md:68-71`'s
  one-beat rule held: 0 agent dispatches inside a handoff. No handoff script exists (item 6b). The stop guard fired 47
  times, 44 of them false "push has NOT landed" fires before 0.1244.0 reached graph, and twice after.
- **Recovery after a compaction:** 91 compactions in pipeline sessions against 135 (40 in one session). Each recovery costs
  a median 54 s, 5.2 calls and 55 KB of reads; the reads are about 15 s of it. The s323 report's 3.0 h upper bound for
  recovery was too high: avoiding the reads is worth at most about 0.37 h a sprint. Calls to the first productive action
  went from 5.2 to 5.9, so the 0.1205.0 and 0.1257.0 recovery changes show no effect. The 0.1194.0 changelog says the
  recovery hook hands the lead a state excerpt; the code has only a narrower snapshot slice.
- **Snapshot:** the budget at write (`snapshot-update.sh:866-882`) is a refusal, not a trim. s324 had 43 budget refusals
  (0 in s323), move-to-history operations rose from 246 to 737, and the snapshot class rose from 3.56 h to 4.73 h, flat per
  active hour (item 6a).
- Readers: `findings/step-route.md`, `findings/hand-lead.md`.

### 6.13 The update flow

Step files: `ai-dlc-update/SKILL.md`

- **What ran:** 28 pull sessions delivering 36 reconcile PRs and 13 self-update PRs between the s323 close and the s324
  close. The lead was active 19.3 h (the update reader; section 5's 18.68 h is the all-off instrument's reading), session span was 41.5 h, and it made 5,164 calls: about $265 to $331 list-equivalent
  (local lead, $0 on the API). The instrument's bucket reads 31 sessions and 36.6 h elapsed, outside the 142.2 h.
  Eighteen of the 28 sessions sat between two lead sessions of the same sprint step: the lead is one seat, so the sprint
  waited while each ran.
- **The driver worked:** `reconcile/pull.sh` shipped in 0.1191.0 and graph ran it from its fourth pull. Lead-active minutes
  a pull fell from 60 to 39, compactions a session from 2.0 to 0.32, asks a PR from 1.15 to 0.53. Calls a pull barely moved
  (207 to 184). Cost has been flat since the thirteenth pull at about 35 to 37 active minutes; the floor of an ask-free
  single-version pull is 23 to 34 active minutes against a design target of 9 to 22.
- **What is left in a pull:** 7 of the driver's 15 asks were "Merge PR?" (84 minutes of waiting) although the operator had
  typed a merge approval 18 times (item 7a); the model still hand-wrote 50 `pull-decisions.tsv` rows and 91 files (7b); 12
  of 25 driver pulls still ran a dry-run (7c); 15 of 25 ran apply twice or more at a mean 15 minutes (7d);
  `ai-dlc-update/SKILL.md` grew from 128,009 B to 144,068 B and was loaded 48 times, and `pull.sh` grew from 515 to 1,670
  lines. Graph's own pre-push gate and PR mechanics are about 12% of session wall.
- **The pace of pulls:** a regression over the 25 driver pulls gives 29.7 + 2.5 minutes per skipped version. One pull a day
  would have cost about 570 minutes against 1,161 (an upper bound of 9.8 lead-active hours). The operator kept the current
  pace on 2026-11-29 (section 9a); the figure is recorded as the price, not as a proposal.
- Reader: `findings/step-update-minor.md`.

### 6.14 The minor steps

Step files: `artifact-consolidation.md`, `bug-investigation.md`, `codebase-inventory.md`, `deep-codebase-analysis.md`, `doc-reconciliation.md`, `doc-repair-backfill.md`

- None of `artifact-consolidation.md`, `bug-investigation.md`, `codebase-inventory.md`, `deep-codebase-analysis.md`,
  `doc-reconciliation.md` or `doc-repair-backfill.md` ran in s324 (cost 0, output 0; the detector finds the known s322
  run of bug-investigation: 28 hits in 4 sessions). Graph's route does not reach them.
- The defect recorded in the s323 report is not fixed: `bug-investigation.md:122` still names one fixed adversarial output
  path, so a second run overwrites the first.
- All kept; nothing to shrink on this evidence. Total size 58,767 B.
- Reader: `findings/step-update-minor.md`.

## 7. What cuts across steps

### 7.1 The lead's own time

| | s321 | s322 | s323 | s324 |
|---|--:|--:|--:|--:|
| Lead calls | 7,082 | 9,304 | 11,744 | 15,372 |
| Calls a story | 283 | 1,163 | 652 | 809 |
| Model hours (reader's clock) | 14.6 | 17.3 | 23.8 | 29.8 |
| Tool hours (reader's clock) | 4.1 | 3.3 | 5.8 | 9.7 |
| Compactions | 57 | 71 | 135 | 91 |
| Median minutes between compactions | 65 | 39 | 18.6 | 26.6 |

- **Where the growth is.** 68% of the extra calls are inside gate validation (4,060 to 6,519). Stories (1,255 to 2,393) and
  implementation (1,183 to 1,966) carry most of the rest. Requirements, carry-over, deploy-validate, sprint review and retro
  all fell.
- **What the growth is.** The unclassified "other" class grew by 3,866 calls: shell look-ups of artifacts, rules and
  scripts (1,096 to 2,635 calls, 1.9 h to 4.8 h), 248 calls to a new harness wait tool, text-only turns, advisor consults
  and snapshot writes (960 to 1,171).
- **What sets the lead's speed.** The local lead is bound by how much it writes: about 10 s per 1,000 output tokens,
  whatever the context size. About two thirds of its output tokens are thinking (an estimate at 3.5 characters a token).
  `deepseek41` wrote at 15.4 s per 1,000 tokens against 9.5 s for `qwen38flash` and carried 37% of the lead's model hours;
  the whole sprint on `qwen38flash` is an upper bound of 4.2 h. The switches were operator `/model` choices and both
  settings are the operator's; this is data, not a finding against a local lead.
- **Context.** Tokens a call rose from 157K to 218K and the lead's total from 1.84B to 3.35B.
- **Built before s324 and their lead-side effect:** typed dispatch briefs 329 calls to 244, and prompts under 800 characters
  13% to 44% (the brief renderer); denied over-limit Reads 156 to 24. Against that, snapshot calls, stop-hook forced
  continuations (69 to 121) and shell look-ups rose. 0.1278.0 (no whole Read over 16 KiB) was installed for the last 1,074
  calls only, too few to judge.
- Reader: `findings/hand-lead.md`.

### 7.2 Waiting on the operator

- **How the 74.7 h is made:** asks 57.0 h (the part inside pipeline operator wait of the 69 asks' 3,663 minutes, 61.1 h; s323 had 38 asks and
  1,368 minutes),
  pause-flag spans 11.0 h, end-of-turn waits ending in an operator prompt 6.7 h. Two artifacts sit inside it: the 6.04 h
  handoff gap and 2.34 h of lead records inside pause spans. The sprint's own operator wait is 66.3 to 68.6 h.
- **It is concentrated and mostly overnight.** Thirteen asks over an hour hold 52.6 h; five of them overnight hold 37.1 h.
  Of the 70.7 h of operator gaps over five minutes, 47.4 h fall between 23:00 and 09:00 at UTC-5 (the offset is taken from
  graph's commit times, an assumption). Capping every wait at 1, 2 or 4 hours leaves 97.4, 109.4 or 123.2 h (a sensitivity,
  not a correction).
- **Nothing ran during the waits.** Same-session lane-idle is 98.2%, the highest of s317 to s324; any subagent anywhere in
  graph was active for 66 of the 3,663 ask-minutes.
- **What the asks were:**

  | Class | Asks | Minutes |
  |---|--:|--:|
  | Needed and unforeseeable | 7 | 479 |
  | Same decision answered before | 22 | 644 |
  | Took the marked recommendation | 24 | 1,061 |
  | No recommendation offered | 13 | 935 |
  | Not a decision (hook-forced, or a status question) | 3 | 544 |

  By option labels alone, 30 asks marked no recommendation and hold 2,337 minutes (64%); in s323 it was 20 of 38 and 649
  minutes. Three of 69 ask texts carry a `path:line` premise (9 of 38 in s323). Six of the ten longest waits are a gate or
  validator refusal the lead could not clear.
- **The mechanisms built for this did not engage.** The standing-rulings record (0.1194.0, installed 2026-11-21T00:58Z)
  ships empty and gains a row only when the operator answers a proposal; the graph lead made none, so the record was never
  created and the 22 repeat asks came to the operator. No pending-decision block was written, so no ask proceeded on its
  recommendation. One of 69 asks had a dispatch beside it. Twelve ask texts now name the lanes that continue (0 of 38 in
  s323); the waits were idle all the same.
- **A notification.** Twelve asks over 30 minutes had no operator event anywhere before the answer: 41.5 h, of which 12.5 h
  fell in waking hours and 29.7 h overnight. The operator declined a notification again on 2026-11-29 with this figure.
- Reader: `findings/hand-asks.md` (the 69-row table is `steps/operator-asks/`).

### 7.3 The test-suite admission wall

- **s324:** 7 real refused launches on 4 agents (9 by the tools reader's detector, which finds 110 on s323; 139 and 21
  distinct readings by the build reader's, including source listings). At least 47 agent-minutes waiting against 1,149 (lower bounds, build
  reader); by the tools reader's first-to-last method at most 48 against 394; and
  at most about 0.8 h on the critical path against 4.3 h.
- **Why it went away:** graph's own changes. Its step-down (graph PR #1340, 2026-11-20) ran 30 times in 14 agents; on
  2026-11-27 the operator had the memory predicate removed from `scripts/pytest_admission.py`. One refusal recurred
  afterwards from a worktree still holding the old predicate.
- **The engine's part:** `suite-admission.sh` was called 124 times and passed straight through, because graph declares no
  `AI_DLC_SUITE_ADMISSION_PROBE`. With a probe declared, the script takes a box-wide lock for the whole suite run
  (`suite-admission.sh:126-162`), so every suite on the box would run one at a time. The variable stays unset. The capacity
  check at `implementation.md:130` is vacuous on graph (item 9d).
- Readers: `findings/step-impl-build.md`, `findings/hand-tools.md`.

### 7.4 Subagent tokens and dollars

- **Totals.** 1,412 spawns and 36,987 calls against 1,147 and 32,218; $1,436 at the five-minute rate against $1,335 (the
  reader's extraction; the roll reads $1,428 and $1,332). Per spawn $1.02 against $1.16. Per story, on 19 and 18 stories,
  $75.6 against $74.2. (The reader's own per-story figures used 14 stories and are wrong; section 11.)
- **Fixed context.** 37.3K to 30.6K tokens a first request; its dollar share 28% to 25%; $370.8 to $361.4 in total.
- **What moved it.** The project block left most roles (804 spawns to 175; $131.6 to $19.9; dev seats still carry it). The
  role contract embedded in every spawn's system prompt since 0.1190.0 costs at most $117.5 a sprint (an upper bound; ai-dlc-77 reprices it at $93.5 to $117.5 with each first call's observed
  cache read, and puts $44.0 of the per-spawn rise on agents re-reading their own role file) and gave most of the saving
  back; the adversary's first request grew from 25.1K to 35.5K tokens.
- **Still reachable.** Nine roles load the skills list (9.5 to 10.8K tokens a spawn): up to $125.5; the six that never used
  the tool, $62.7 (item 9a).
- **Do not build:** a one-hour cache for subagents. It is a net loss of $211 on s323 and $237 on s324; the s323 report's
  $63 row ignored the write premium.
- **Other.** 0.1229.0's chunked reads cut denied role-file reads from 0.69 a spawn to 0 with no rise in reads. The opus
  share of calls rose from 44% to 48% by seat mix; no role's model binding changed. API-error deaths fell from 36 ($19.3)
  to 0. Deploy-validate's ops seats are bound to opus ($20.0 on one check); a cheaper binding is unmeasured.
- Reader: `findings/hand-tokens.md`.

### 7.5 Repairs that introduce defects

One pattern recurs in three steps of s324 and is treated as its own subject:

- **Requirements:** a pass-1 CRITICAL (a contradiction between the SPEC and the PRD) was introduced by the elicitation
  repair, which fixed one document; pass 2 flagged one more repair-introduced MAJOR.
- **Architecture:** the review cycle stopped at the pass cap with two repair-introduced CRITICALs; at the gate, repairs
  between adjudication passes introduced duplicated prose and a stray pointer line, and each cost a pass.
- **Sprint review:** adversary pass 2 found a CRITICAL created by the pass-1 fix; four of its findings are defects in fix
  code, and the fix's own review ran 0.9 minutes.
- **Carry-over:** both pass-2 MAJORs were on repair-written text.

A repair is reviewed by the next full pass, which re-reads everything and costs a pass. The cheaper shape is a review
scoped to the repair's diff, run before the pass counts as closed (items 8d and 4b).

### 7.6 Tools, serial tails and the advisor

- **Tool runtime.** The lead's Bash time rose from 4.45 h to 7.68 h; subagents' fell from 21.0 h to 15.8 h. New wall
  clock: `validate-escalation-resolution.sh` at 50 to 120 s a call (11 s in s323); `check-owed-derivations.sh` 0.57 h in
  the lead; `validate-mutation-red.sh` 0.52 h to 2.4 h of agent time (twice the calls at twice the cost a call). A new
  blocking wait tool holds 6.65 h in the lead and 3.5 h in subagents, most of it waiting that used to sit in
  `wait-for-deliverable.sh` (9.9 h to 3.3 h in subagents). The lead's `git push`: 127 calls and 1.44 h against 71 and
  0.47 h.
- **Who the lead waits on.** Wall clock with any agent running 37.8 h against 39.0 h; with exactly one, 24.2 h against
  24.8 h. Remediator solo time fell from 9.9 h to 6.1 h, on engines that predate the later remediator releases.
- **Dead agents and rejections.** Deaths 44 to 2; cap-rejected spawns 10 to 0; denied or over-limit Reads 15.5% to 6.0%
  of subagent Reads.
- **The advisor.** 427 calls in the window, 2.84 h, median 24 s (the engine's rule text says "near 100 seconds", which is
  stale). After a compaction, of 94 results read: a named error caught in 21% (42% in s323) and a stale summary warned off
  in 26% (15%). The recurring catch is the compaction summary's "next step" disagreeing with the snapshot. The touchpoint
  before a push, merge or deploy has the most calls (108, 0.76 h) and the lowest sampled catch rate; the per-touchpoint
  tags carry about 25% error. Hooks forced 70 of the calls. The advisor's dollars are not recorded in the transcripts.
  Kept as it is.
- Readers: `findings/hand-tools.md`, `findings/hand-advisor.md`.

## 8. Ranked action plan

Ordered by the wall-clock hours of s324 an item can remove (UPPER BOUND), largest first. Rows overlap. The operator chose on
2026-11-29 to file all ten (section 9a). Each item lands as numbered work on the goal entry named; a new entry was filed
only for item 10.

| Rank | Item | Parts | UPPER BOUND on s324 | Goal entry |
|--:|---|---|---|---|
| 1 | A story is dispatched when its predecessor's branch exists, by program | 1a the join beat prints the unblocked stories and dispatches them before gate-lane work; 1b ordering edges are declared apart from content edges; 1c the bookkeeping script syncs the planning copy | 35 to 51 calendar h; at most about 12 h in-session (an assumption) | BL-1186 |
| 2 | The operator-wait mechanisms engage | 2a a recommendation and a `path:line` premise on every ask, enforced; 2b a standing ruling proposed when an ask repeats a decision; 2c a reading of why no ask proceeded on its recommendation; 2d a refusal the lead cannot clear stops only its own lane | The sprint's 68.6 h is the ceiling: 2,337 min carry no recommendation, 644 min repeat a decision, 1,061 min took the recommendation | BL-972 |
| 3 | The final story gate as a program | 3a the dispatch-guard parse fix; 3b checks 5 and 22 as arms (Check 19 dropped from gate 3 and the bug-investigation gate by operator ruling), a standing waiver not re-judged; 3c gate 3 started by program | The 44 h queue of four stories; 195 story-minutes of late QA; part of 19.8 h of lead gate time | BL-1186 |
| 4 | Step-closing gates | 4a judgment checks only to the adjudicator; 4b re-adjudicate only what failed; 4c extension rows with no scope recorded by the program; 4d a reading of the consults that followed the gate hook's denials, a deny arm removed only where it guards an action the program now owns and its consults caught nothing; 4e a Check 29 lint at SPEC authoring; 4f the locked-anchor validator's empty pass | About 2 h (the architecture gate 174 to about 50 min; about 34 min of refusals) | BL-819 |
| 5 | Late steps | 5a `retro-open.sh` guards; 5b the escalation check reports everything at once and runs fast again; 5c the retro beside deploy-validate's decision loop; 5d deploy's read-only checks in one block; 5e a decision shape check; 5f the consumer extension's required steps printed at entry | About 3 h (1.4 + 0.75 + 0.8 + 0.35 + 0.75, overlapping) | BL-1189 |
| 6 | The lead's own time | 6a snapshot budget met by an automatic move; 6b a handoff script; 6c one look-up command; 6d the slow start-up script; 6e forced continuations | About 4 to 5 h (snapshot class 4.73 h, look-ups 4.8 h, handoffs 2.4 h are the classes, not the savings) | BL-819 |
| 7 | The update flow | 7a no merge ask; 7b decisions recorded by the driver; 7c no dry-run; 7d one apply; 7e the skill file split | About 5 h of 19.3 h lead-active (outside the 142.2 h) | BL-1190 |
| 8 | Stories and the planning cycle | 8a party briefs by the generator, and a guard; 8b stable strategy ids; 8c a reading of the 25%-rewrite rule; 8d a repair record for any MAJOR, and the generated repair brief; 8e option reach in the decision form; 8f dispatchers | About 1 h of wall and $100 to $170; 8e up to 8.1 h of operator wait | BL-1175 |
| 9 | Tokens | 9a the skills list off for roles that never use it; 9b the embedded role contract; 9c step files back to their judgments; 9d the vacuous capacity check | $62.7 to $125.5 (9a); $93.5 to $117.5 at most (9b) | BL-1187 |
| 10 | The measuring instrument | 10a to 10g (section 10) | Accuracy: about 8.4 h of s324 is misattributed today | BL-1265 |

**Sequencing.** Eleven parts are buildable now with no overlap on the batch's other releases: 1a with 1c, 2a, 4b, 4f,
5a with 5b, 6a, 7a with 7c, 8b, 8d with 8e, 9a with 9d, and 10. Parts that start from another release's landed tree:
2b, 3a, 3b, 3c, 4a with 4c, 5d to 5f, 6b, 8a. Parts that need a reading or a design first: 1b, 2c, 4d, 4e, 5c, 6c, 6e, 7b, 7d,
8c, 9b. Item 7 edits the update skill, which is a bootstrapping file. Items 1, 2c, 2d, 3c, 4e, 5c, 6b, 8d to 8f and 9c
change step or role prose about sprint flow, so their contract review walks real sprints.

**Outside the engine.** For graph, through the operator: the deploy extension's gates that did not run; graph's Check 915
and Check 929, which still ask about merges; graph's QA override, which keeps the old background-wait text; per-check
`gate_types` on graph's extension checks; graph's three builds in sequence at deploy (5 to 7 minutes).

## 9. Decisions

### 9a. Operator decisions (2026-11-29)

1. **Sprint 324 is not the joint measurement sprint.** The measurement is taken on a later sprint. BL-819 item 3 stays
   open.
2. **All ten items of section 8 are filed.**
3. **A push notification on a pending ask stays declined**, asked again with the 12.5 h waking-hours bound.
4. **The pace of engine pulls during a sprint stays as it is**, asked with the 19.3 lead-active hours and the alternatives
   of step boundaries, once a day, and between sprints.
5. **`AI_DLC_SUITE_ADMISSION_PROBE`.** The operator asked what value to set on graph. The finding returned was to leave it unset
   (section 7.3).

### 9b. Decided from evidence under the standing rule (reported, not asked)

| Subject | Decision | Evidence in a line |
|---|---|---|
| Post-compaction advisor call | Kept unchanged | 94 results read: 47% caught an error or a stale summary; hooks force 70 calls; cost 2.84 h for all 427 calls |
| Elicitation as a separate round | Kept | Productive in every planning step of s324 (stories 3 CRITICAL and 38 MAJOR; requirements 3 CRITICAL; carry-over about 20 substantive MAJOR) |
| Carry-over's single final pass | Kept as built | 2 spawns and $3.5; both findings on repair-written text |
| Sprint-review adversary pass 2 | Kept when a fix added code | It found a CRITICAL the pass-1 fix created; "pass 2 is a script" is refuted |
| The five-role sprint-review panel | Kept | Sole-source MAJOR from two roles in one sprint; no role is cut on one sprint |
| ui-direction | Kept | One seat, $1.7, one real catch |
| Deploy-validate's deferred-criteria discharge | Kept | The launch-template catch; $20.0 |
| Freshness check, pre-staging audit, visual check in deploy-validate | Kept as scripts, prose cut to the judgments | No catch in four sprints; each is already a script, so the cost is the prose (item 9c) |
| Round dispatchers in requirements and carry-over | Removed where the lead can spawn the seats (item 8f) | About $8 and $5.6; under a minute of wall each |
| A one-hour cache for subagents | Not built | Net loss of $237 on s324 |
| The engine's admission probe on graph | Not set; the vacuous check goes (item 9d) | Section 7.3 |
| The six minor steps | Kept | Did not run; nothing to measure |

### 9c. Proposed and not adopted

| Proposal | Why not |
|---|---|
| A push notification on a pending ask | Declined by the operator (9a item 3) |
| Pulls at step boundaries, once a day, or between sprints | The operator kept the current pace (9a item 4) |
| One unsharded adversary in place of carry-over's sharded pass 1 | A trial, not a change: a single reader may find less; recorded in `findings/step-carryover.md` |
| Cutting carry-over's dev seat | $2.6 and 2 unique MAJOR in one sprint; a zero would be a floor |
| A cheaper model for deploy-validate's ops seats | Quality unmeasured; the launch-template catch came from that seat |
| A hosted lead, or a ruling on the lead's model | A local lead is a goal; the model figures are data for the operator |

## 10. Instrument

The reconciliation's control holds (section 3). These defects were found in this run and are filed as BL-1265; none is
corrected in the tables of section 4, and each is stated where it matters.

| # | Defect | Effect | Fix |
|--:|---|---|---|
| 10a | `SET_RE` (`extract.py:131`) reads a `--set current_step_file` quoted inside another argument as a step declaration | s323: 0.5 h, 38 calls and 1 spawn moved from deploy-validate to retro; s324: none | Skip a match inside an open quote; the reconciler's `extract_fix.py` does and reproduces the s323 report's rows exactly |
| 10b | A gap that crosses a sprint edge is charged whole to the later sprint | s324: 6.04 h of handoff idle booked as retro operator wait (the only such gap over five minutes in s317 to s324) | Treat the first record after an edge as an idle tail when its gap starts at or before the edge |
| 10c | Lead records inside a pause span are charged as operator wait | s324: 2.34 h (0.16 h in s323) | Charge only the span's idle part |
| 10d | `roll.py` needs hand constants for a new sprint | s324 printed token-equivalent PENDING and no per-story figures | Derive the story count and the pricing sprint; this commit adds `STORIES[324]` and `FALLBACK[324]` only |
| 10e | A record is labelled by the last step pointer seen | s324: an update session (1.14 h) under deploy-validate; 11 requirements spawns ($18.95) under pre-step; 54 stories spawns ($73.9) and 75 min of review under implementation; a 0.10 h retro label from a Read during route work | Label by the pointer in force at each record |
| 10f | `route-fresh-start` is a step file outside the step order | 0.14 h folded into route | Add it |
| 10g | A wait on a background command the lead started is booked as operator wait | s324 deploy-validate: 95 of 226 minutes | Class it as tool wait |

Only 3 of s324's 67 label changes came from the pipeline's own declarations (13 of 36 in s323), although 27 bare
declarations ran: the declarations mostly agree with the read rule, so they rarely decide a label.

The runbook's control command omitted `ROLL_CACHE_TIER=0` and is corrected in this commit.

## 11. Corrections to earlier published figures

- **s323 report, compaction recovery (its section 7.1a):** an upper bound of 2.7 to 3.0 h. Recovery is a median 54 s, of
  which reads are about 15 s; avoiding the reads is worth at most about 0.37 h a sprint.
- **s323 report, the single-adjudicator final gate:** a seat forecast at about $0.5 and a saving of about $52. Measured:
  about $1.5 a seat and about $22.
- **s323 report, a one-hour cache for subagents:** a $63 saving. It is a net loss ($211 on s323, $237 on s324).
- **s323 report, section 4:** s323 spawns 1,138 counted 8 from update sessions; the pipeline bucket is 1,130. Its
  deploy-validate 5.5 h and retro 2.7 h read 5.0 h and 3.2 h on today's instrument (defect 10a); the report's own figures
  are the right ones. Its API dollars were at the one-hour cache-write rate.
- **s323 report, update sessions:** 8 sessions and 8.12 h used a hand edge; on the derived edge the same window holds 10
  sessions and 10.14 h.
- **Older backlog lines:** implementation with its gates read $20.7 a story for s320 and $31.9 for s323; today's instrument
  reads $18.7 and $30.4. s324 is compared on today's instrument only.
- **This run's readers:** the token reader counted 14 stories for s324 from story branches; the sprint built 19. Its "$74
  to $103 a story" is $74.2 to $75.6. The timeline reader's "none of the update sessions interrupted a step" is corrected
  by the update reader: 18 of 28 sat inside one sprint step. The timeline reader's "five pre-branch update sessions, 5.05 h"
  is four and 6.10 h. The inventory reader's two not-built rows are corrected in section 5. The lead's assignment said
  s324 "planned on 0.1259.0"; planning ran on 0.1232.0 to 0.1241.0. The stories reader's "pass 2 failed on the
  25%-rewrite rule and forced passes 3 to 5, $48.7" is corrected in section 6.5 (the rule changed no verdict), and the
  token reader's $117.5 for the embedded contract is an upper bound (section 7.4); both from ai-dlc-77's later reading.
  The timeline reader's "31 engine versions" is 29 (its count included header lines). The build reader's "six late
  stories" is five. The sprint-review reader's "19 runs of the integration check, 0 `RESULT PASS`" did not separate
  the two modes: re-derived from paired calls it is
  20 runs in s324, 17 of them with `--suite`. None of the 17 has a `RESULT PASS` on
  record: 3 ran in the foreground (1 `RESULT FAIL`, 1 errored, 1 with no result line) and 14 in the background,
  where the lead later read `SCRIPT_EXIT=2` eight times, four of them beside `suite_exit: 0` in the same read.
  2 of the 3 runs without `--suite` printed `RESULT PASS`.
  A background run that was never read back is unknown, not a pass or a fail.
- **Operator text typed while the lead was working.** The extraction and the asks reader take operator turns from
  `user` records; text typed mid-turn is stored as a queued-command attachment instead, and neither reads it. s323 holds
  19 such human records and s324 holds 33 (1,296 and 1,700 non-human ones excluded). Re-run with them counted, no
  figure published in this report moves: the deploy-validate split in 6.10, the handoff figures in 6.12 and the asks
  figures in 7.2 are unchanged, because every one of the 52 was typed while the lead was working and none sits inside
  a wait. Counts the report does not publish move (a route script's human turns for s321 and s322, a deploy script's
  human-record counts). The extraction's per-unit count of human turns would rise (236 to 288 for s323, 266 to 299
  for s324, from the code; not run), which BL-1265 owns. Not read: the update-flow reader's human-turn counts in
  6.13. Findings:
  `pipeline-efficiency-s324-opportunities-b273/findings/midturn-reader.md`.

## 12. Not established and not measured

- **The operator's timezone** is not recorded; UTC-5 is taken from graph's commit times.
- **Whether the fixes that arrived mid-sprint work:** the Check 33 fix (0.1238.0), the lane-record path fix (0.1240.0),
  check 7 by script (0.1280.0), the in-process convergence validator (0.1279.0). Each needs the next sprint.
- **Why `check-owed-derivations.sh` slowed, and whether a release already removed it** (available; not done).
- **Why no ask proceeded on its recommendation** (available in the transcripts; it is plan part 2c).
- **Whether any later check noticed the deploy extension's gates that did not run** (available in the retro's gate
  records; not done).
- **Survival of planning findings to shipped stories and tests** (available; long; not done by any reader).
- **The in-session share of the late-start bound** (the 12 h is scaled by span, not measured).
- **The advisor's dollars** (not available: its tokens are not in the transcripts).
- **Three outcome readings** (BL-974, BL-1030, BL-1166) come from sub-readers and were not re-derived by their reader;
  BL-972's figure was found independently by two readers.
- **Inline figures.** The route reader and the requirements reader computed some counts inline; their texts say which.
  The timeline reader's tables were re-run from saved scripts.
- **Unreconciled residuals:** s323 requirements spawns 180 against 182 and compactions 135 against 134; the wait script's
  s322 call count 478 against a backlog entry's 502.

## 13. Reproduce

The method as a runbook: [`../plans/pipeline-efficiency-analysis.md`](../plans/pipeline-efficiency-analysis.md). The readers,
their scripts and the committed outputs are listed in
[`pipeline-efficiency-s324-opportunities-b273/README.md`](pipeline-efficiency-s324-opportunities-b273/README.md).

```
export EXTRACT_WIN_END=2026-11-29T22:00:00Z
B=docs/analysis/pipeline-efficiency-s317-s320/scripts; A=docs/analysis/pipeline-efficiency-s317-s318/scripts
python3 -I $B/extract.py $OUT && python3 -I $A/spawns.py $OUT && python3 -I $A/analyze.py $OUT && python3 -I $B/roll.py $OUT > $OUT/roll.txt
# control, into a second directory: pin 2026-11-20T04:20:00Z with
# EXTRACT_EDGES=hand EXTRACT_RELABEL=0 EXTRACT_OPWAIT=0 EXTRACT_FORK_DEDUPE=0 EXTRACT_IDLE_TAIL=0 EXTRACT_SPLIT_SEGS=0 ROLL_CACHE_TIER=0
# its roll.txt must be cmp-identical to pipeline-efficiency-s323-complete-b261/out/roll.monotone-clock.txt
```

`scripts/extract-chain.sh.txt` and `scripts/control2.sh.txt` in the report directory are the two commands as run; the paths
inside them name this run's scratch directory. Shell scripts are committed as `<name>.sh.txt`: run one with
`bash <name>.sh.txt`, and where it calls a sibling, copy the directory and strip the `.txt` first.
