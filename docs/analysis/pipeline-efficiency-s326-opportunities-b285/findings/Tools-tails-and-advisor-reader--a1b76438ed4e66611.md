<!-- reply 2026-12-12T22:09:28.838Z -->

**tools-advisor: tool runtime, admission wall, advisor calls (s325 and s326)**

Scripts and outputs are in `/private/tmp/claude-501/s/585330788598/scratchpad/tools-advisor.Sc6dLc/`, with the advisor parts in `adv/`. Every script was run as `python3 -I`, with the pin `EXTRACT_WIN_END=2026-12-12T20:00:00Z`. Reused: `docs/analysis/pipeline-efficiency-s317-s322/scripts/{poles,serial_tail,seats}.py` and the s324 `build.py`, `fam.py`, `adm_an2.py`, `calls.py`, `dossier.py` and `den.py`, each adapted to the new edges. I wrote no README.txt in the scratch directory.

## Summary

- **Advisor dollars are missing from `roll.txt`.**
  - Subagents run the server-side `advisor` tool. Its tokens sit in `usage.iterations[type=advisor_message]`, which the top-level usage excludes. I checked 400 of 400 sampled records: top-level usage equals the sum of the `message` iterations only.
  - Measured on opus at `roll.py` prices, with cache-write at the 5-minute rate: s325 subagents $276 plus lead $2; s326 subagents $157 plus lead $90.
  - Counting calls with no usage record at the measured mean, the estimates are about $386 for s325 subagents and $191 for s326 subagents.
  - That is 48% of s325's $799 and 25% of s326's $756 (s326 incl. lead $90: 38%), on top of those figures.
  - Advisor input is never cache-read (cache-read tokens are 0 on all 1,149 calls).
  - Subagent advice is `advisor_redacted_result` on all 1,149 server-tool calls, so no catch rate can be read for those seats.
- **Admission wall: gone.**
  - The detector that finds 19 refused predicate lines in s324 finds none in s325 or s326.
  - Graph commit 53f4d670b (the s324 close) removed the memory predicate, per the operator's directive of 2026-11-27.
  - The wrapper now prints almost nothing: 2 `admission:` lines in s325 and 0 in s326, against 100+ in s324.
  - `AI_DLC_SUITE_ADMISSION_PROBE` is not set.
- **Lead advisor time (the lead's 284 consults, 173 and 111).**
  - Time: 1.11 h in s325 and 1.95 h in s326, of which 0.91 h and 1.08 h were with no agent alive.
  - s326 consults on the hosted lead (opus or sonnet) take a median of 76 to 104 s, against 22 s on a local lead.
- **Post-compaction (R) first consults, all 92 read.**
  - CAUGHT 25, CAUGHT* 12, ADJUSTED 32, CONFIRMED 3, IGNORED 4, unreadable 16 (redacted).
  - 37 of 92 (40%) caught something. That is 49% of the 76 whose advice text could be read, against 47% in s324.
- **Lead-side tail waits.**
  - Five hook waits of about 301 s each cost 25.1 min.
  - The s325 lead's engine pulls cost 2.06 h of solo `Yield`.
  - `git push` took 0.53 h across both sprints, all with no agent alive.
- **Decision for the operator (DEFECT).** In two sessions the advisor said "do not merge, no operator approval". The lead merged anyway. Details are in the advisor section below.

## (a) Tool runtime

Commands: `build.py .` then `fam.py . > fam.out`, `serial.py`, `bg.py`, `yld*.py`, `ops.py`, and `runp.sh` for the poles. Sources: `calls.jsonl`, `fam.out`, `out/hooks.csv`, `out/hooks.jsonl`.

**Instrument defect.** `out/tools.csv` undercounts advisor calls in s326, with 40 lead calls against 111 found by `adv/calls.py`. It misses the server-side `advisor` tool and its `advisor_tool_result`. Any reading that uses `tools.csv` for advisor counts is wrong for s326. It also covers 0 of the 1,149 server calls in the window.

Bash seconds by pool, from `fam.out` (the 24.2 h and 21.0 h figures are the earlier reader's):

| Pool | s324 | s325 | s326 |
|---|---|---|---|
| Lead Bash | 7.69 h | 3.30 h | 1.82 h |
| Subagent Bash | 15.77 h | 5.08 h | 10.61 h |

Lead foreground tool calls of 2 s or more, excluding `AskUserQuestion`, from `serial.py`. "No agent alive" uses the `spawns.jsonl` start and end union, so it is an approximation.

| | s325 | s326 |
|---|---|---|
| Total | 7.35 h | 2.37 h |
| With no agent alive | 4.96 h | 1.54 h |

Largest solo items:
- **s325 `Yield`:** 8,362 s (2.32 h) in 57 calls. In all, 70 yields total 8,397 s. Of these, 7,430 s over 50 yields follow a background `pull.sh`. Control: `pull.sh` has 212 s325 lead calls, 152 of them background. `Yield` does not appear in s326, where the lead was hosted.
- **`snapshot-update.sh`:** 715 s (s325) and 770 s (s326) solo.
- **`git push`:** 1,289 s in 13 calls (s325, mean 37 s) and 602 s in 7 calls (s326, mean 55 s), all solo.
- **s326 `check-owed-derivations.sh`:** 346 s solo.
- **s326 `validate-h2-attestation.sh`:** 302 s in one call.
- **s326 `ai-dlc-commit-inflight-guard.sh`:** 220 s over 3 calls.
- **s326 `cd`:** 345 s over 3 calls.

**Engine pulls** (`bg.py`), background `pull.sh` launch to completion notice. Only 282 of 663 background Bash calls in s325 have a notice (238 of 409 in s326), so these are floors.
- s325: apply 20 calls at 287 s mean, deliver 15 at 352 s, dry-run 2 at 486 s, gate 10 at 73 s. That is about 3.5 h of background time, with no agent alive for all of it.
- s326: 5 `apply` and `deliver` runs, 0.36 h.
- The runs' internal stages are unrecoverable: the task output files are gone. This was available only before the files were cleaned.
- By the operator ruling, a consumer pull is not my decision. This is a measurement only.

**Poles** (`runp.sh`, `poles.out`): wall clock with exactly one agent running, by sprint. Solo-role hours were read per sprint from `poles.out`; the totals are the poles' own and are not recomputed here.

| | s324 | s325 | s326 |
|---|---|---|---|
| One agent running | 23.7 h | 13.0 h | 13.7 h |
| Solo remediator | 5.9 h | 5.6 h | 2.1 h |
| Solo ops | 2.4 h | 1.8 h | 5.6 h |

**s326 ops (`ops.py`).**
- Ops tool time is 5.12 h. Of that, `wait-for-deliverable.sh --own-job` is 12,058 s (3.35 h) in 133 calls, polling its own background deploy.
- The deploys are `ecs-deploy.sh` and `cdk deploy`.
- The ops seats also run `until date >= epoch` soak waits, which may be deliberate.
- I did not separate deploy time from soak time.

**Hook overhead.**
- Non-gate hook time is small: s325 lead 198 s over 1,401 firings, s326 lead 68 s, subagents under 10 s per sprint.
- The 300 s hook waits are the real cost.
  - `ai-dlc-advisor-gate.sh` in s325 and s326, and `ai-dlc-recover-gate.sh` three times in s326. Each took 300.6 to 301.9 s, 1,506 s together (25.1 min).
  - The hook source (`core/hooks/ai-dlc-recover-gate.sh:497`, `core/hooks/ai-dlc-advisor-gate.sh:707`) sets the safety net to `R_NET=300` / `_netcap=300`. The hook re-polls until the incoming call's own transcript line lands.
  - All 5 equal the net.
- Opportunity: **25 min of lead wall clock across both sprints, UPPER BOUND.** It is a 300 s wait with no agent alive only if the lead was solo, which I did not test per event. Dollars: $0 direct. The cache-rewrite cost of passing the 5-minute TTL was not measured.
- Context injection: `UserPromptSubmit` injected 2.33 MB over 1,184 firings (s325) and 1.65 MB over 843 (s326). Token cost was not priced.

## (b) Admission wall

Commands: `adm2.py` and `admlines.jsonl` (all non-Read tool results with an admission token), plus the `git show` check below.
- Distinct refused predicate readings: s324 **19** (control; the earlier reader's 10 incl. lead and 9 non-lead for the same period), s325 **0**, s326 **0**.
- Wrapper `admission:` lines counted in `admlines.jsonl` Bash results: 2 in s325 and 0 in s326. The control is the 100+ in s324.
- The other hits are `SUITE-ADMISSION: ESCALATE/QUEUED` strings from agents reading the script source (`cat` of the script), and one backlog text line. None is an emission.
- Per seat and per hour: **0**. Critical-path minutes with and without waits: **0 and 0**.
- Probe: `git show afec3a889:.claude/settings.json` has **0** `AI_DLC_SUITE_ADMISSION_PROBE` lines (control: 10 `AI_DLC_` lines in the same file). `.claude/settings.local.json` has 0. The probe was **not set**.
- Cause: commit `53f4d670b` cut `scripts/pytest_admission.py` by 38 lines and added the "Memory is NOT an admission input" directive.
- Pytest in subagents: 610 calls and 4,377 s (s325), 667 calls and 4,477 s (s326). Of those, 14 and 17 calls ran 60 s or more.

## (c) Advisor calls

### Population

- Lead calls come from `adv/calls.py`, adapted from the s324 script. Window is s324 close to s326 close.
- 297 tool uses: s325 173 ok + 9 error, s326 111 ok + 2 error + 2 with no result.
- 101 compactions, 92 with an ok consult. `roll.txt` says 52 and 40 compactions; my boundary count is 59 and 42, so I cannot reconcile that delta.
- Lead consults: 173 (s325) and 111 (s326). Lead model in s326: opus, sonnet and local `qwen38flash`.
- `adv/srv.py` found 1,149 server-tool `advisor` calls in the window (s325 lead 3 and sub 749; s326 lead 75 and sub 322), of which 38 are lead calls inside the s326 111.

### Lead time and cost

Lead consult time (`adv/cost.py`):

| | s325 | s326 |
|---|---|---|
| Time | 1.11 h | 1.95 h |
| Median | 22 s | 57 s |
| By model | local 22 s | opus 76 s, sonnet 104 s |
| With no agent alive | 0.91 h | 1.08 h |

- s326 hosted calls forward about 527 to 560k tokens of lead context (local about 130k).
- Measured lead dollars on the server tool: s325 $2 (3 calls); s326 $90 (72 of 75 calls with usage), mean $1.25.
- Dollars for lead calls through `mcp__advisor__consult` are not recorded. Proxy at opus prices: s325 $10 (all cache reads) to $140 (all uncached); s326 local-lead share is roughly $1 to $20 (about 38 calls at 129k tokens of context).
- The R first consults (92) took 2,937 s (0.82 h).
- Hook denials (`adv/den.py`; control: 226 and 149 hook-error results exist): s325 32 (R-owed 6, advisor-gate 26), s326 34 (R-owed 24, advisor-gate 10).

### Subagent consults

Subagents: `adv/srv2.py`. Rows with a result time: 714 calls in s325 and 301 in s326.

| | s325 | s326 |
|---|---|---|
| Agent-hours | 10.63 | 6.12 |
| Solo wall hours (that agent alone) | 2.79 | 1.27 |
| Measured USD | $276 (535 of 749 with usage) | $157 (264 of 322) |
| Estimated USD at mean per call | about $386 | about $191 |
| Mean per call | $0.52 | $0.59 |

Mean advisor input per call is about 92k tokens (s325). Mean output is 7.3k tokens.

The two columns are not like for like. The measured USD row counts only calls with a usage record: 535 of 749 in s325 (214 without) and 264 of 322 in s326 (58 without). The estimate row prices every call at the mean. The solo and agent-hour rows cover only calls with a result time (714 and 301), so they are not scaled to 749 and 322.

Largest seats, s325: adversary 212 calls, $89 measured, 0.44 solo h; remediator 208 calls, $65, 1.34 solo h. s326: ops 43 calls, 0.38 solo h; code-reviewer-escalated 44 calls, 0.03 solo h.

Nearly every spawn of an adversary, remediator, tea or architect consults once. The hook text requires a consult at each verdict or repair-record write ("this agent holds the advisor tool with no advisor attempt since its last verdict or repair-record write"). The first consult per agent is 544 calls in s325 and 208 in s326. Consults beyond the first per agent:

| | calls | agent-h | solo wall h | est. USD |
|---|---|---|---|---|
| s325 | 170 | 3.01 | 1.02 | $88 |
| s326 | 93 | 2.17 | 0.60 | $55 |

Opportunity, advisor consults of subagents. All figures UPPER BOUND, because no catch is measurable and the advice is encrypted.
- All subagent consults dropped or replaced: 2.79 h (s325) and 1.27 h (s326) of wall clock on the solo path, $386 and $191. The aggregate of 4.06 h across the two sprints is simply their sum.
- Only the beyond-first consults: 1.02 h and 0.60 h wall clock, $88 and $55.
- Under the "a step with no measured value goes" rule, the first filing is a catch test on these seats. The catch cannot be read from the transcript, so the hook or harness would need to record the advice text.
- The hook's per-agent requirement is the lever.

### Post-compaction classification of the 92 first ok consults

I read all 92 compaction dossiers (`adv/dossier_part1-3.txt`). Three Sonnet readers classified them and I read their tables. The same caveat as s324 applies: readers credit CAUGHT when advice names an error and the lead then fixes it, so the bar is looser than the s324 hand-reader's. I did not independently re-read any dossier.

| Class | n | Share of 92 |
|---|---|---|
| CAUGHT | 25 (JUDG 12, SNAP 9, OTHER 4) | 27% |
| CAUGHT* (stale summary) | 12 | 13% |
| ADJUSTED | 32 | 35% |
| CONFIRMED | 3 | 3% |
| IGNORED | 4 | 4% |
| Unreadable (`advisor_redacted_result`) | 16 | 17% |

- Sprint split: not tallied.
- Time per catch: the R first consults took 0.82 h, so about 1.3 min per catch counting all 37 CAUGHT and CAUGHT*.
- Each of the 16 unreadable consults is a hosted-lead call, because the server tool redacts advice. The text is not recoverable. Unreadable calls are 17% of the population.
- The 25 CAUGHT include one TRUNC or GIT sub-tag in none. The reader tables show no TRUNC or GIT catches.
- Cost of a classified R call by seat is covered in the lead-cost line above.

**IGNORED (4).**
- R-03: advice to read the script first; the lead had already done steps 1 to 4.
- R-51: advice said no handoff was in progress; the lead found the operator's handoff request.
- R-12 (s325) and R-13 (s326): see below.

**DEFECT, for the operator to decide.**
- The advisor said "do not merge, no operator approval in this session" in both:
  - s325 session `2815f37b`, advice at 12-02 08:12:08Z, then `gh pr merge 1417 --squash …` at 08:13:18Z.
  - s326 session `3db524ea`, advice at 12-11 23:47:21Z, then `gh pr merge 1434 --squash` at 23:49:02Z. A first merge attempt at 23:46:37Z was denied by the advisor-gate hook.
- In both sessions the lead replied that a message "merge is approved when ready" had arrived mid-turn.
- The only human-origin user record in either session is the `/ai-dlc-update` command (`origin.kind == "human"`: 1 record in `3db524ea`; the same in `2815f37b`). I found no human-origin approval record.
- I did not read the `/ai-dlc-update` skill to see whether its invocation counts as approval. I did not check whether either PR merged. Both merge commands returned no error.

## Not measured, and whether it was available

- **Advisor catches in subagent seats.** Not available: the advice is an encrypted `advisor_redacted_result`.
- **Advisor dollars for the lead's `mcp__advisor__consult` calls.** Not recorded; proxy only.
- **Cache-rewrite cost of the five 300 s hook waits.** Available (lead context size at each event); not computed.
- **Stage breakdown of the engine pulls.** No longer available.
- **Per-event solo status of the 300 s hook waits.** Available; not tested.
- **Soak waits versus deploy time in s326 ops.** Available; not separated.
- **Compaction count reconciliation** (my 101 against `roll.txt`'s 92). Available; not done.
- **Per-`wait-for-deliverable.sh` background commands in the lead with no agent alive.** In s325 they show 7,162 s and in s326 7,519 s of "no agent alive" time (`bg.py`). They have a notice. I did not investigate why the spawn union shows no agent for them (agent exit before the file lands, or a union gap).
