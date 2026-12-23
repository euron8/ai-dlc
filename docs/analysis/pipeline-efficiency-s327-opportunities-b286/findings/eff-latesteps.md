<!-- reply 2026-12-23T06:48:45.948Z -->

**Implementation, gates, sprint review, deploy-validate and retro reader (s327, pin 2026-12-23T06:00Z)**

**Plain summary**
- None of these steps has run in sprint 327, so there are no new timings or dollars for them.
- Most of last round's late-step fixes are built and installed in graph (0.1365.0). Their effect is NOT MEASURED until a sprint runs these steps.
- Two built items will not fire as things stand: graph has no runnable deferral checks, and its extension gate checks are still recorded by hand.
- The largest new openings are starting retro's read-only work while you are validating production (about 15 min), and running the sprint-review adversary beside the party round (about 15 min).

## 1. The steps did not run

Population: 15 lead transcripts with messages from 12-12T19:47Z to the pin, executed calls only (`ran.py`, `p1.py`).

| Step file | Lead Reads | Set as `current_step_file` |
|---|--:|--:|
| `implementation.md` | 0 | 0 |
| `sprint-review.md` | 0 | 0 |
| `deploy-validate.md` | 0 | 0 |
| `retro.md` | 0 | 0 |
| control `stories-test-strategy.md` | 85 (3 sessions) | 1 |

- `_dispatch-protocol.md` is not zero. It had 3 lead Reads in 2 planning sessions (12-13 and 12-15) and 2 subagent Reads (12-22), all for planning rounds.
- **Seats** (`out/spawns.jsonl`): s327 has 254 adversary seats, 0 qa and 0 code-reviewer. Its 39 `dev` seats all carry planning-step labels. The 6 gate-adjudicators are planning gates.
- A `gate-1/2/3` description match returns 0 for s327, against 50 for s326 and 51 for s325.

**The three graph commits are consumer maintenance, not sprint work.**
- All three squash commits are on the sprint branch.
- `perf(scripts)…` (#1441, `5dcc75091`) came from session 123d82dd, which was following an ai-dlc brief (`docs/reviews/graph-exclusion-importer-scan-brief.md`).
- #1443 (`9cfa543a4`) and #1444 (`5d8dddd0c`) came from 5f81c28a, an `/ai-dlc-update` session.
- #1443 closes `OWED-LC-E4-DEPLOY-VALIDATE-903B`. That id first appears in the 2026-11-20 pull commit, so it predates s326's deploy-validate. The commit body says "Operator decision"; I did not find the ask.

## 2. Ranks 2 and 4: what the next sprint will run with

| Item | State at 32812dc6d | Enforcer, release |
|---|---|---|
| `UNBLOCKED` printing | Closed, premise false: it printed in both s325 cases and the lead's `tail -3` cut it (`docs/backlog.md:2983`) | none needed |
| Dev report to gate-start lag | Not built. Measured calendar effect 0 h (`:2984`) | — |
| Gate-3 serial rule | Not built. 0 h saving (`:2986`); rule still at `implementation.md:520-526` | prose |
| Gate-3 lead rows | Engine prints `LEAD-ROWS:` (`gate-transition.sh:777-787`). **Graph's 4 extension check files have 0 `GATE_ARM`** | script, 0.1348.0; engine half of GATE_ARM 0.1286.0 |
| `ListAgents` polling | Hook installed and registered in graph | hook, 0.1348.0 |
| Refuse vacuous integration PASS | `SUITE-VACUOUS` / `SUITE-NOT-REGISTRY` (`sprint-integration-check.sh:120,154`) | script, 0.1348.0 |
| No lead commit during a repair wave | `ai-dlc-commit-inflight-guard.sh`, registered in graph; graph's §3 override cannot shadow a hook | hook, 0.1344.0 |
| Held-story declaration | `validate-held-stories.sh --gate-population` (`:125ff`). No gate arm runs it, and a story leaves Checks 1 and 4 only if the lead files an authorization naming it | prose-enforced, 0.1348.0 |
| Retro rule-file audit re-run | `retro-close.sh:414-432`, refuses the commit | script, 0.1348.0 |
| Spent waiver re-ask; node OOM | Held stories as above; waiver-dash and OOM defects fixed | 0.1343.0 |
| Scripted deferral reconciliation | `retro-close.sh falsifiers` (`:683`). **Graph has 0 `Falsifier:` lines** (controls: 398 and 448 `Status` hits), so it has nothing to run | script, 0.1348.0 |
| 3b/4b beside smoke | `deploy-validate.md:232-240` | prose, 0.1348.0 |
| Scripted pre-roll record | `deploy-validate-run.sh:306`; `discharge` refuses placeholders (`:481`) | script, 0.1348.0 |
| Record-merge guard | `deploy-validate-run.sh:141-147`, tree reproduction | script, 0.1348.0 |
| Live mutations authorized with PR approval | Only "batch asks known at the same point" (`deploy-validate.md:891`); the PR-approval ask is graph's | prose, 0.1349.0 |
| Retro beside the checkpoint | Not built; `deploy-validate.md:944-965` routes to retro only after validation | — |
| Retro-branch smoke, `cdk diff`, gitleaks during the deploy pause | Not built (graph's) | — |
| Pre-staging rule cut | Gone (`grep` 0; 1 hit at 0.1342.0) | 0.1348.0 |
| Gate-2 freeze asked before gate 3 | `gate-transition.sh:50-51`, `implementation.md:537-548` | script, 0.1358.0 |

**Installed state.** Graph is on 0.1365.0.
- Four of the five step files, `gate_run.py` and the `ListAgents` hook are byte-identical to 0.1368.0.
- `deploy-validate.md` differs only in its two placeholder command lines.
- The commit guard is the 0.1365.0 version (0.1366.0 changed it).

**Related entries.**
- BL-809's record-only route is built (`implementation.md:590-599`) and still owes a sprint.
- BL-845 and BL-847 had an arm waiting on `docs/smoke-surface.txt`. That file now exists on graph's sprint branch.

## 3. Fresh look

**Sizes, bytes/lines**

| File | 0.1342.0 | 0.1350.0 | now |
|---|---|---|---|
| `implementation.md` | 61,049/791 | 60,838/788 | 61,216/790 |
| `_dispatch-protocol.md` | 24,084/379 | 24,084/379 | 24,203/380 |
| `sprint-review.md` | 12,988/221 | 12,433/208 | 12,433/208 |
| `deploy-validate.md` | 64,840/955 | 67,409/979 | 67,562/980 |
| `retro.md` | 90,493/1469 | 92,752/1499 | 92,737/1499 |

### Opportunities (all UPPER BOUND)

| # | Tier | Change | Hours, sprint measured | Dollars | Where |
|--:|---|---|---|---|---|
| N1 | DEFECT | Dispatch the sprint-review adversary with the party round; one disposition, one repair wave | ≤16 min (s326), ≤15 (s325) | ~$0, same seats; lead tokens not measured | `sprint-review.md:54-134` |
| N2 | DEFECT | At checkpoint presentation, dispatch retro's party seats and close-out gather; run `retro-open.sh` and dispositions after the reply | ≤15.3 min (s326: open 1.5 + seats 13.8), ≤4 min (s325) | $0 | `deploy-validate.md:929-962`, `retro.md:105-107` |
| N3 | DEFECT | Graph adds `GATE_ARM` rows (graph-side, through the operator) | ≤115 agent-min on a serial chain, about 2 h (s326) | ≤$24.4 at 1 h cache-write, about $20.7 at 5 m | graph `extensions/checks/*.md` |
| N4 | DEFECT | Graph writes `Falsifier:` lines, or the built script does nothing | ≤20-30 min (s326) | ≤$11 lead | `retro.md:525-550`, graph backlog |
| N5 | NOTE | Partition the single 4b seat by story group | ≤20 min (s326) | ~$0 | `deploy-validate.md:562-569` |
| N6 | NOTE | Shard sprint review's serial fan-in repair. Whether its rows share files is not measured | ≤25 min (s326) | about equal | repair dispatch in `_gate-procedures.md` |
| N7 | NOTE | Dispatch pre-roll production reads during the sprint-review gate, not after PR approval | ≤17.1 min (s326 ops seat) | unchanged ($5.09) | `deploy-validate.md:61-79` |
| N8 | NOTE | One script runs retro's machine audits and renders the table; today the lead runs them one by one and writes it | ≤5.9 min (s326 audit and prep phase) | not separable | `retro.md:425-460, 790-812` |
| N9 | NOTE | Script the layer-entry audit instead of spawning an analyst to run one script | not measured | one small seat, not measured | `deploy-validate.md:445-452` |

- **N2 caveat.** `retro-open.sh` carries only commits that exist when it runs, so it must stay after the reply. The seats and gather only read.
- **N2 versus the old bound.** The previous 1.3 h included s326's one-off 46.9 min database downsize. The repeatable ceiling is the checkpoint wait (31.5 min in s326), and the retro work that fits inside it is about 15 min.
- **N7 caveat.** The existing rule to re-read before any later roll still binds.

**Gate-3 judgment rows** (committed implementation verdict files, `g3.py`)

| Check | s321-s326 (125 files) | s323-s326 (83 files) |
|---|---|---|
| 2 (unresolved HARD_BLOCK) | 0 FAIL | 0 FAIL |
| 5j (duplicate keys, previous gate status; 29 rows) | 0 FAIL | 0 FAIL |
| 8 | 0 FAIL | 0 FAIL |
| 10 | 0 FAIL | 0 FAIL |

- 8 and 10 stay by your ruling (`docs/backlog.md:2863`, which records one check 8 FAIL in a wider set of 187 verdicts).
- 5j is mechanical and could become a script row.
- Check 2 guards a rare, serious miss. Fold it into the 2a/2c scripts rather than drop it.
- Removing a row does not remove the seat ($1.1 to $1.4 each, 14 seats in s326), so the saving is a small share of that and about 0 h.
- The earlier "7 of 11 never failed" is wrong for 11 and 11a, which have 2 and 6 FAILs over s321-s326.

**Operator touchpoints without a default.**

| Touchpoint | Where |
|---|---|
| QA requirement divergence (has a marked recommendation) | `implementation.md:276-281` |
| Sprint-review scope ask | `sprint-review.md:21-25` |
| PR approval | graph's |
| Destructive-operation authorization | `deploy-validate.md:135-138` |
| Exhausted smoke loop | `:383-412` |
| Locked-requirement disposition | `:855-861` |
| Production checkpoint | `:934` |
| Retro carry HARD_BLOCK | `retro.md:73-79` |
| Red retro check | `:1062-1079` |

These are money, destructive or step-reserved decisions, rightly outside the 30-minute rule, so I recommend no defaults. The gain is in timing: s325's two locked-requirement waits (475.9 and 547.8 min) belong to rank 1.

**Should these be three lead-driven steps?** Keep three, but overlap the last two.

| Part | Needs | Available | Who |
|---|---|---|---|
| Sprint review | composed tree | implementation close | seats and lead dispositions |
| Merge and roll | review PASS, PR approval | after review | operator, ops |
| Smoke, 3b, 4b | rolled build | after roll | script and ops |
| Checkpoint | 3b/4b and requirement coverage | after those | operator |
| Retro seats and gather | sprint artifacts, merge record, live reads | **at checkpoint** | seats |
| Retro dispositions | last production-validation disposition (`retro.md:559-561`) | after reply | lead |
| Retro commit, merge, finish | dispositions | after reply | script |

Sprint review is the last check before an irreversible merge, so it stays separate. Merging the files would only lengthen what the lead re-reads.

**Who reads retro's output (new, s327 sessions)** (`rd.py`)

| s326 retro output | Hits in s327 sessions |
|---|---|
| retro document (87 KB) | 0 Reads; 7 shell commands in 2 sessions |
| audit anchors | 11, in 1 session |
| push-candidate ledger (control) | 174, in 14 sessions |

- This is not enough to cut the document. s327's own retro has not run, and the s325 document was read 9 times inside s326's retro.
- It supports trimming the drafted prose (26.0 and 32.5 min draft phases in s325 and s326, overlapping N4).
- `retro-artifacts` is deleted by `finish`, so a zero there says nothing.

## Not measured, and whether it was available
- **Effect of every built item:** not available until a sprint runs these steps.
- **Step-file ranges not read this round** (available):
  - `implementation.md`: 1-125, 216-285, 386-514, 678-736
  - `_dispatch-protocol.md`: 1-199, 290-380
  - `deploy-validate.md`: 1-32, 277-371, 481-561, 686-854
  - `retro.md`: 133-223, 333-424, 576-762, 868-1001, 1104-1232, 1262-1499
- **Graph's side of the retro-before-validation seam:** a search of its `CLAUDE.md`, runbooks and skills found no match. That search had no control, so I make no claim.
- **Party transcript and next-inputs readers:** my patterns had no positive control, so I report neither.
- **`ListAgents`:** 4 calls in the s327 window against 432 in one s325 gate. The lead model was not checked, so I do not credit the hook.
- **Lead dollars for N1, and whether fan-in rows share files:** available, not done.

Scripts, outputs and `README.txt` are kept in `/private/tmp/claude-501/s/993211726063/scratchpad/impl-late-reader.L3StKq/`.
