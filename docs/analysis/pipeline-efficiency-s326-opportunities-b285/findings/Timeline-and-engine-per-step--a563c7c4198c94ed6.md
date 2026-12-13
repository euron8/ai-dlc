<!-- reply 2026-12-12T21:59:44.007Z -->

Neither sprint was a joint measurement sprint. s325 ran 21 engine pulls and almost every step straddled several engines. s326 ran one pull, in the middle of implementation, so it was two engines with one split step. The lead model also differed between the sprints, which confounds any s325-versus-s326 comparison.

## Answer to the key question

- **s325: no.**
  - It started on 0.1281.0 and ended on 0.1337.0, with 21 reconcile PRs and 9 self-update PRs merged in the window (#1398–#1429).
  - Every step before sprint-review, plus handoff, ran across 3 to 22 engines.
  - Only these ran on one engine: carry-over-evaluation on 0.1311.0, and sprint-review, deploy-validate and retro on 0.1337.0. That is about 7.6 h of roughly 28 h non-pre-step lead active time.
- **s326: no, but close.**
  - 0.1337.0 had been stable since 2026-12-06 08:57Z, and the sprint began on it.
  - One pull, 0.1337.0 to 0.1342.0, merged 2026-12-11 23:49Z as PR #1434, during implementation. The ai-dlc-update lead session ran 23:00–23:51Z.
  - Steps before that moment ran on 0.1337.0, and sprint-review, deploy-validate and retro ran on 0.1342.0.
  - Implementation is the one step on two engines: 86% on 0.1337.0 and 14% (about 1.5 h) on 0.1342.0.
- **Lead model:** s325's lead was local; s326's lead was hosted opus, then sonnet and qwen. Details are in the lead-session timeline below.
- **Pull-time bias:** engine times below are the merge time of the `.ai-dlc-version` change on the sprint branch. The self-update step is live before that merge, so an engine could be in force up to one pull session (about 25–60 min) earlier than shown.
- **Verdict stamps:** the gate-adjudication `*.verdict.json` files carry no engine field. Their keys are only `schema_id, gate_type, gate_series_id, gate_nonce, generated_at, adjudicator_agent_id, catalog, verdicts`, and the control returned 22 and 19 files. I joined `generated_at` to the engine timeline instead.
  - s325's 22 verdicts fall on 0.1311.0 (1), 0.1324.0 (2), 0.1325.0 (2), 0.1328.0 (1), 0.1330.0 (10), 0.1332.0 (2) and 0.1337.0 (5).
  - s326's 19 verdicts: 16 implementation on 0.1337.0, and 1 retro plus 2 sprint-review on 0.1342.0.

## Engine timeline

Source: `/private/tmp/claude-501/s/585330788598/scratchpad/timeline.4NuRHZ/eng.sh` run on the s325 sprint branch (from 4a66b7ce2) and the s326 branch (from 492de71de). Times are UTC. The PR merge times from `gh pr list` agree with them (for example #1434 merged 23:49:07Z).

| Merged (UTC) | Engine |
|---|---|
| 11-29 22:01 | 0.1281.0 (s325 starts) |
| 11-30 06:37 | 0.1282.0 |
| 11-30 11:09 | 0.1290.0 |
| 11-30 11:53 | 0.1292.0 |
| 11-30 12:57 | 0.1305.0 |
| 11-30 13:36 | 0.1306.0 |
| 12-01 00:23 | 0.1307.0 |
| 12-01 01:21 | 0.1311.0 |
| 12-01 11:06 | 0.1312.0 |
| 12-01 12:00 | 0.1314.0 |
| 12-01 12:30 | 0.1315.0 |
| 12-01 19:11 | 0.1321.0 |
| 12-02 08:13 | 0.1323.0 |
| 12-02 10:18 | 0.1324.0 |
| 12-03 02:48 | 0.1325.0 |
| 12-03 08:21 | 0.1327.0 |
| 12-03 09:06 | 0.1328.0 |
| 12-04 19:15 | 0.1329.0 |
| 12-04 20:05 | 0.1330.0 |
| 12-05 15:48 | 0.1331.0 |
| 12-05 16:27 | 0.1332.0 |
| 12-06 08:57 | 0.1337.0 (s325 closes 12-08 00:28Z on it; s326 starts on it) |
| 12-11 23:49 | 0.1342.0 (s326 closes 12-12 19:46Z on it) |

## Per-step engine table (lead segments)

Source: `se.py` (output `se.out`) over `out/segs.jsonl`. Active hours are spread evenly over each segment, and `gate-validation[x]` is folded into `x`. Start and end are the first and last lead segment, UTC. Because steps recur, a start and end can span days of idle time.

**s325 (carry-over)**

| Step | Start – end (UTC) | Lead active | Engines | Engine share |
|---|---|---|---|---|
| carry-over-evaluation | 12-01 02:32 – 05:46 | 2.1 h | 1 | 0.1311.0 100% |
| requirements | 12-01 05:46 – 12-02 09:05 | 3.5 h | 4 | 0.1311 21%, 0.1315 6%, 0.1321 56%, 0.1323 17% |
| architecture | 12-02 09:05 – 12-03 04:29 | 5.9 h | 3 | 0.1323 2%, 0.1324 72%, 0.1325 25% |
| stories-test-strategy | 12-03 04:29 – 12-04 20:45 | 4.3 h | 3 | 0.1325 53%, 0.1328 39%, 0.1330 8% |
| implementation | 12-04 20:45 – 12-06 09:38 | 7.5 h | 3 | 0.1330 55%, 0.1332 37%, 0.1337 8% |
| sprint-review | 12-06 09:38 – 11:28 | 1.4 h | 1 | 0.1337 100% |
| deploy-validate | 12-06 11:28 – 12-07 22:29 | 2.5 h | 1 | 0.1337 100% |
| retro | 12-07 22:29 – 12-08 00:28 | 1.6 h | 1 | 0.1337 100% |
| handoff (recurs) | 12-01 06:35 – 12-07 21:46 | 2.1 h | 10 | 0.1311 15%, 0.1315 11%, 0.1321 3%, 0.1323 5%, 0.1324 4%, 0.1325 5%, 0.1328 12%, 0.1330 30%, 0.1332 12%, 0.1337 4% |
| route-fresh-start | 12-01 02:22 – 12-04 14:01 | 0.6 h | 2 | 0.1311 19%, 0.1328 81% |
| route (recurs) | 12-01 02:22 – 12-07 22:18 | 0.2 h | 10 | spread over 0.1311 to 0.1337 |
| ai-dlc-update pre-step | 11-30 05:41 – 12-07 22:17 | 9.6 h | 22 | the pull sessions themselves |

- The 9.6 h pre-step figure is the `se.py` lead total. The `steps.csv` bucket reads 9.20 h active, plus 6.68 h agent wait and 5.49 h operator wait.

**s326 (bug)**

| Step | Start – end (UTC) | Lead active | Engines | Engine share |
|---|---|---|---|---|
| bug-investigation | 12-10 22:44 – 12-11 06:39 | 2.4 h | 1 | 0.1337 100% |
| implementation | 12-11 03:14 – 12-12 04:55 | 10.5 h | 2 | 0.1337 86%, 0.1342 14% |
| handoff | 12-11 18:47 – 22:42 | 0.5 h | 1 | 0.1337 100% |
| sprint-review | 12-12 04:55 – 13:42 | 5.0 h | 1 | 0.1342 100% |
| deploy-validate | 12-12 13:42 – 17:42 | 2.2 h | 1 | 0.1342 100% |
| retro | segments start 12-08 01:23 | 1.5 h | 2 | 0.1342 100% |
| route, route-fresh-start, pre-step | 12-10 22:36 – 12-12 18:26 | 0.0–0.8 h | 2 | 0.1337 50–95% |

- The 12-08 01:23 start of the s326-attributed retro segment is before s326's first session (12-10), so it is the tail of s325's retro session. That session ended 12-09 01:56Z.
- The real s326 retro ran on 12-12 and shows 0.1342.0 100%. The "0.1337.0:0%" in `se.out` is the s325 tail, about 0 h. This is a sprint-edge attribution artifact.

Snapshot `current_step_file` history, `snap.sh`:
- **s325:** requirements 12-01 06:50Z, architecture 12-02 09:35Z, stories-test-strategy 12-03 05:58Z, implementation 12-04 21:00Z, sprint-review 12-06 09:39Z, deploy-validate 12-06 11:28Z, retro 12-07 22:31Z.
- **s326:** bug-investigation 12-11 03:14Z, implementation 08:22Z, sprint-review 12-12 04:55Z, deploy-validate 13:49Z, retro 17:43Z.

## What each sprint was

**s325: variant carry-over, "base-sweep-coinbase-offramp"** (`s325/sprint-status.yaml`, branch `ai-dlc/carry-over/base-coinbase-offramp`).
- **Stories:** 10 planned, 10 done, no deferred ACs, none added. `story-325-N` carries 10 ids, and the 10 `dev/sprint-325/story-*` branches match.
- **Planning route:** the full planning sequence ran: carry-over-evaluation, requirements, architecture, stories-test-strategy, then implementation.
- **PRs:**
  - #1430 sprint PR, merged 12-07 00:17Z.
  - #1431 follow-up (stale-head merge), 00:50Z.
  - #1432 retro, 12-08 00:16Z.
  - The 30 ai-dlc-update PRs (#1398–#1429, excluding #1404 and #1416) are the engine pulls.
- **Operator events** (D-S325 rulings in the c9ea0c40a snapshot):
  - 12-04: the 903b organic-window read failed (P5 RED), so rolls were held.
  - 12-05: hook repair authorized ("you broke it, you fix it"). The partition-review-diff pre-push refusal had blocked story 3.3.
  - 12-06: sprint PR, merge and `ecs-deploy.sh rebalancer` approved.
  - 12-06 19:41Z: the AC5 failure was waived with "consider it passed", releasing the rolls.
  - 12-07 03:55Z: authorized firing the live Base offramp PUT.
  - 12-07 04:06Z: authorized firing the Coinbase press.
  - 12-07 12:10Z: ruled that the authorization satisfies AC11.
  - 12-07 21:31Z: descoped LR coverage.
- **Incidents:** the roll deadlock, re-keyed on 12-06 (D-S325-26); the 13 ReadTimeouts on `/api/unified-analysis`, filed as a defect (CO-S325-TESTUNIFIEDANALYSIS-13-READTIMEOUTS-OPEN-DEFECT).

**s326: variant bug, "Rebalance trigger inconsistency (base + matic)"** (`implementation-artifacts/sprint-status.yaml` at afec3a889, branch `ai-dlc/bug/rebalance-trigger-inconsistency`).
- **Stories:** 6 planned at the bug-investigation commit e8db97ec3, grown to 10. Stories 1.7 (12-11 03:12 EST), 1.8, 1.9 and 1.10 (12-11 15:24 EST) were added during implementation. 9 are done. Story 1.3 (sgd133 retirement) is `ready-for-dev`, held as the operator's release-time action, and stays in scope rather than deferred. All `deferred_acs` lists are empty.
- **No planning steps, and why:** the sprint routed as `pipeline_variant: bug` with first step `bug-investigation.md`. That file's purpose is to "investigate… create a targeted fix story, then route to implementation". The route-fresh-start bug-signal branch (route-fresh-start.md:139) sets `pipeline_variant = "bug"`. Requirements, architecture and stories-test-strategy never run on this path. The snapshot history shows bug-investigation going straight to implementation, and `steps.csv` has no requirements, architecture or stories rows for 326.
- **PRs:**
  - #1433 fix(infra) restoring the Aurora work_mem kB values (S326-1.2), merged 12-11 04:38Z.
  - #1434 the engine pull.
  - #1435 sprint PR, merged 12-12 14:49Z.
  - #1436 retro, merged 19:39Z.
- **Production and operator events:** these are in the 12-12 snapshot and git log, read at c9ea0c40a and afec3a889.
  - 12-11 12:04Z: "Keep blocked, fix first".
  - 12-11 16:00Z: rulings on G1b, G3 and G3b.
  - 12-11 18:47Z: two graph-node restarts approved.
  - 12-12 02:42Z: two red rows accepted as misses.
  - 12-12 04:53Z: exit with 1.3 held.
  - 12-12 08:49Z: PR merge and deploy approved.
  - Rolls ran 15:23Z (aggregator, rebalancer on both networks, MonitoringStack).
  - Aurora writer downsized to t4g.medium.
- **Incidents:** a gitleaks pre-commit stash on 12-12 05:42Z rolled back three running remediators and the append-only journals. The recorded rule is never to commit while a dispatched agent can still write. An E2BIG PC was filed, and a Base burst was investigated and found not to be pipeline-caused.

## Lead sessions

Session ids are 8-character prefixes, and the transcripts are in `~/.claude/projects/-Users-n8-git-graph/`. Times are UTC. Models come from per-message `model` fields in the transcripts (`mod.py`). Counts are raw assistant messages and are higher than the deduped figures in `roll.txt`.

**s325 (local lead throughout, except two short hosted-opus sessions)**

| Session | Start – end | Skills | Model(s) |
|---|---|---|---|
| 7246b222 | 11-30 05:41 – 11:11 | ai-dlc-update | qwen38flash, then deepseek41 from 07:08 |
| 2986f781, 88acdcb9 | 11-30 11:13 – 12:58 | ai-dlc-update | deepseek41 |
| fb5560b7, baa96622 | 11-30 12:59 – 13:37 | ai-dlc-update | claude-opus-5-5 (127 calls) |
| c9254ff9 | 11-30 22:45 – 12-01 01:23 | ai-dlc-update | deepseek41 |
| e201e5fc | 12-01 02:19 – 07:10 | ai-dlc | deepseek41, then qwen38flash from 06:47 |
| bb2caaf5 to 21a8328e | 12-01 07:11 – 12-02 02:57 | ai-dlc and ai-dlc-update alternating | qwen38flash |
| 2815f37b, 6f6d316f | 12-02 07:32 – 09:38 | ai-dlc-update, ai-dlc | qwen38flash, then deepseek41 from 08:49 |
| 330ffe91, bc951132 | 12-02 09:53 – 23:12 | ai-dlc-update, ai-dlc | deepseek41 |
| 90d123aa to 2628286f | 12-03 01:13 – 09:07 | ai-dlc-update, ai-dlc | qwen38flash |
| 02fa396f, e1805468 | 12-04 05:58 – 18:28 | ai-dlc | qwen4a3b, qwen4a3b-8bit |
| fff25cf9 | 12-04 18:32 – 20:05 | ai-dlc-update | deepseek41 |
| 038453ec | 12-04 20:14 – 12-05 14:57 | ai-dlc | qwen4a3b, then deepseek41 from 04:32 |
| e9681866 to 3e4039cc | 12-05 15:22 – 12-07 21:46 | mostly ai-dlc | deepseek41 |
| 686d3690 | 12-07 22:16 – 12-09 01:56 | retro and party-mode | deepseek41 |

s325 had 29 lead units in all (the table groups some of them), with 15 of them ai-dlc-update pull sessions.

**s326 (hosted lead)**

| Session | Start – end | Skills | Model(s) |
|---|---|---|---|
| e0e421e9 (full id e0e421e9-9f94-44c1-b35e-5258225dee47) | 12-10 22:36 – 12-11 19:31 | ai-dlc, 12 compactions | claude-opus-5-5, 3,252 messages |
| 45a68cea | 12-11 19:59 – 22:42 | ai-dlc | qwen38flash to 20:13, then claude-sonnet-5-5 |
| 3db524ea | 12-11 23:00 – 23:51 | ai-dlc-update (the 0.1342 pull) | qwen38flash |
| 822ff83c | 12-11 23:51 – 12-12 19:46 | ai-dlc, bmad-party-mode, 27 compactions | qwen38flash until 12-12 13:33; sonnet 13:33–14:49; qwen 14:53–17:11; sonnet 17:11–19:46 |

- **Switch:** the lead moved from local qwen/deepseek to hosted opus at the s325-to-s326 boundary, so s326 begins hosted opus. The last local session, 686d3690, ended 12-09 01:56Z and e0e421e9 started 12-10 22:36Z. The hosted lead then dropped to sonnet plus local qwen after 12-11 ~19:31Z.
- **What ran on which lead model:** by `steps.csv`, bug-investigation and most of implementation ran on opus. Sprint-review and deploy-validate ran mostly on qwen38flash with some sonnet. Retro ran on sonnet.
- **Confound:** the engine split in s326 lines up with a lead-model change. Hosted opus covered the first ~17 h, and the post-pull period ran on qwen and sonnet. Any s326 before/after read across the 0.1342 pull is also a model read.

## Findings

- **NOTE:** `roll.txt` counts s326 lead calls as opus 1,946 and sonnet 754. My raw transcript counts are higher (opus 3,252 in e0e421e9), probably streaming duplicates. I used my counts only for switch times. The reader that owns costs should use the deduped figures.
- **NOTE:** the verdict.json files cannot stamp an engine, so any claim "gate X ran on engine Y" rests on the `.ai-dlc-version` join with the merge-time bias above.

## Not measured, and whether it was available

- **Self-update commit times:** not taken for the 9 self-update PRs and the unmerged `origin/ai-dlc-update/*` branches. They are in `git log --all`, and the reconcile-branch commit times would tighten the pull timestamps by minutes.
- **Subagent engine:** I did not split subagent steps by engine, only lead segments. The same engine timeline applies, but the join was not run.
- **Hosted versus local cost per step:** not measured, because cost belongs to the other readers.
- **Skipped as not needed for this brief:** the s325 retro doc, per-story PR titles, and the s326 `dev-downsize` details.

Scratch directory with all scripts and a README: `/private/tmp/claude-501/s/585330788598/scratchpad/timeline.4NuRHZ/` (`eng.sh`, `se.py`, `se.out`, `vj.py`, `mod.py`, `st.py`, `ss.py`, `snap.sh`, `eng325.txt`, `eng326.txt`).
