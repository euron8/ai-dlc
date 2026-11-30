<!-- reply 2026-11-29T22:35:16.615Z -->

Operator wait in s324 is 74.7 h on the roll.txt reading. Most of it (61.1 h) is 69 `AskUserQuestion` calls, and 41.5 h sits in 12 waits where no operator event was recorded in any project until the answer arrived. That total includes 6.0 h that is a sprint-edge artifact, so 68.6 h is the figure for the sprint's own waits. Nothing in the fixes built for repeat asks (standing rulings, proceeding on a recommendation) was exercised in s324. The scratch directory is `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-asks.hxydSK`. The full 69-row table is `table_final.txt` there, in the 9-column layout of part 2.

## Summary

- Of the 74.7 h, 57.0 h is asks and 11.0 h is pause-flag spans (the lead stopped to wait for the operator's next prompt). The other 6.7 h is end-of-turn waits that end in an operator prompt.
- The extractor charges 83.5 h to s324. The other 8.9 h (4.1 h asks) is in update-only sessions that roll.txt leaves out.
- The wait is concentrated. 13 asks over an hour make 52.6 h, and five of them were overnight (37.1 h).
- Nothing was running anywhere in graph during the waits. The same-session lane-idle figure is 98.2%, the highest of s317 to s324. An any-subagent-anywhere check puts running time at 66 of 3,663 ask-minutes.
- Standing-rulings record: never created in graph and never consulted in s324. 0 asks were answered from it, 0 proposals were made, 0 hook denials.
- Proceeding on a recommendation: 0 pending-decision blocks.
- Dispatch-then-ask was installed all sprint. It reads 1.4% adjacent dispatch (1 of 69) against the 9.5% close bar.
- One thing moved. 12 ask texts now say which other lanes continue, against 0 of 38 in s323. The waits still read idle.
- Class split: 22 asks (644 min) repeat an earlier decision. 24 (1,061 min) took the marked recommendation. 30 asks (2,337 min, 64% of ask minutes) marked no recommendation.

## Part 1: asks by class (class per runbook action 5)

My rules, applied in this order:
- **E** is not a decision: a hook-forced or status question.
- **B** repeats an earlier decision.
- **C** took the marked recommendation.
- **D** had no recommendation marked and the operator took the first option.
- **A** is everything else: the operator redirected or chose a non-first option.

| Class | s324 asks | s324 min | s323 asks | s323 min |
|---|--:|--:|--:|--:|
| A needed and unforeseeable | 7 | 479 | 17 | 562 |
| B same decision answered before | 22 | 644 | 10 | 381 |
| C took the marked recommendation | 24 | 1,061 | 6 | 327 |
| D no recommendation offered | 13 | 935 | 2 | 95 |
| E not a decision | 3 | 544 | 3 | 2 |
| Total | 69 | 3,663 | 38 | 1,368 |

The s323 column comes from the earlier reader's hand classes (section 7.2). I did not re-derive it, and its rules may differ from mine. A same-rule comparison from the option labels alone:

| Option-label reading | s324 asks | s324 min | s323 asks | s323 min |
|---|--:|--:|--:|--:|
| all questions took the marked recommendation | 30 | 1,252 | 13 | 499 |
| some questions took it | 3 | 9 | 4 | 218 |
| recommendation marked but not taken | 6 | 65 | 1 | 1 |
| no recommendation marked | 30 | 2,337 | 20 | 649 |

- The 3 class-E asks are #47 and #48 (the Stop hook demanding a push the operator never asked for) and #62 (537 min, a status question: "have you fired the PUTs?").
- The 22 class-B asks:
  - 8 merge-confirmation asks on reconcile or refactor PRs (#4, 5, 13, 14, 15, 43, 49, 54, 56). Their question text mostly cites the operator's earlier merge approval.
  - 7 override and conflict-hunk asks: #2, 7, 8, 11, 12, 21, 42.
  - 3 Check 22 waiver asks (#34, 66, and #52-53 on suppression scope).
  - #55, #64, and #52-53, where the operator said "I thought I already ruled on this".
- Regex floors against `operator-answers-history.md` before 2026-11-20:
  - Override and readopt: 20 prior answers, 8 of them "Readopt (Recommended)".
  - Check 22 and waiver questions: 31 prior.
  - Merge-PR questions: 10 prior.
  - Conflict-hunk questions: 0 prior, so that family began this sprint. Derived by `fam.py`.

## Part 2: the 69 asks

Class codes are A to E as above. "Engine" is the version installed at ask time: for #1 to #8 from the pull log, for the rest from `engine-timeline.txt`. Wait is in minutes.

```
# | UTC start | sess | step | engine | wait | ask | answer | class
1 | 11-20T11:18 | 4a8191 | update | 0.1174.0 | 2 | pytest workers, CLAUDE.md move, hold audit | 2 recs taken; "ask ai-dlc and proceed" | C
2 | 11-20T18:33 | a13456 | update | 0.1177->0.1189 in flight | 0.3 | 4 override-drift rows | readopt x4 (rec) | B
3 | 11-20T18:34 | a13456 | update | same | 0.3 | 2 LC-E4 verdicts | both rec | C
4 | 11-20T19:43 | a13456 | update | same | 0 | merge reconcile PR #1345 | merge now | B
5 | 11-20T20:14 | acc779 | update | 0.1189.0 | 0.4 | merge reconcile PR #1346 | merge now (rec) | B
6 | 11-20T23:20 | 422c89 | update | 0.1190->0.1195 pulls | 1.8 | 4 swept state files in PR | keep out (rec) | C
7 | 11-20T23:32 | 422c89 | update | same | 9.9 | retro override sections | rebase on core (rec) | B
8 | 11-20T23:54 | 422c89 | update | same | 6.9 | same hunks, digest required | rebase (rec) | B
9 | 11-21T01:36 | 5ccc89 | route | 0.1195.0 | 4.1 | confirm s324 scope | confirm | D
10 | 11-21T02:27 | 5ccc89 | carry-over | 0.1195.0 | 0 | item 2 premise false, layers | both layers | A
11 | 11-21T15:52 | b769bd | update | 0.1202.0 | 142.3 | one retro-override hunk | take core (rec) | B
12 | 11-21T18:16 | b769bd | update | 0.1217.0 | 0.2 | re-issued same conflict | confirm (rec) | B
13 | 11-21T20:12 | 498607 | update | 0.1217.0 | 15.2 | merge PR #1362 | merge | B
14 | 11-21T20:38 | 498607 | update | 0.1217.0 | 0.1 | merge PR #1363 refactor | merge | B
15 | 11-22T14:37 | af1be0 | update | 0.1221.0 | 25.2 | merge PR #1368 | merge now | B
16 | 11-22T23:05 | 027749 | gate[co-eval] | 0.1232.0 | 119.6 | Check 33 nonce, NOT-YET-AUTHORED | authorize | D
17 | 11-23T01:08 | 027749 | gate[co-eval] | 0.1232.0 | 8.5 | gate-run path for Check 33 | align 33 to 29 | D
18 | 11-23T02:18 | 027749 | requirements | 0.1232.0 | 3.8 | HODL direction; byte-pin | sell ETH (rec); re-scope | C
19 | 11-23T02:40 | 027749 | requirements | 0.1232.0 | 3.8 | D-5 keys, D-6, pinned items | all 3 non-conflicting | C
20 | 11-23T03:46 | 027749 | requirements | 0.1232.0 | 489.8 | D-6 reach of removed defaults | HODL + gas defaults | D
21 | 11-23T14:44 | c95312 | update | 0.1235.0 | 12.7 | 3 dev-override hunks | keep ours + pointers (rec) | B
22 | 11-23T19:50 | 619297 | architecture | 0.1235.0 | 19.1 | review cap at pass 3 | one more repair (rec) | C
23 | 11-23T21:25 | 619297 | gate[arch] | 0.1235.0 | 0.5 | Check 29 stalled | final repair (rec) | C
24 | 11-23T21:44 | 619297 | architecture | 0.1235.0 | 1.2 | gate pass 4 | dedup + pass 5 (rec) | C
25 | 11-23T22:06 | 619297 | architecture | 0.1235.0 | 46.0 | gate pass 5 | grader fix (rec) | C
26 | 11-23T23:17 | 619297 | stories-test | 0.1235.0 | 129.6 | how 2 carry-over items close | both rec | C
27 | 11-24T01:37 | 619297 | stories-test | 0.1235.0 | 15.0 | preflight pool scope; quote=sim | both rec | C
28 | 11-24T04:33 | 619297 | stories-test | 0.1235.0 | 449.8 | lane-join failed, hand-assembly | approve (rec) | C
29 | 11-24T12:28 | 619297 | handoff | 0.1235.0 | 21.1 | handoff push blocked by hook | rename (rec) | C
30 | 11-24T14:51 | a8a5d2 | stories-test | 0.1235.0 | 0 | AD-19 order; roll owner; wallet | first option x3 | D
31 | 11-24T18:13 | a8a5d2 | stories-test | 0.1235.0 | 9.4 | re-open Remove-button story | re-open (rec) | C
32 | 11-24T21:53 | a8a5d2 | impl | 0.1235.0 | 32.7 | dead alerts; 4.1 counters; SSM | all rec | C
33 | 11-25T00:47 | a8a5d2 | impl | 0.1235.0 | 77.6 | 5.9 merge vs the one deploy | merge first (rec) | C
34 | 11-25T04:04 | b65014 | gate[impl] | 0.1235.0 | 0 | Check 22 undeclared role | OVERRIDDEN waiver | B
35 | 11-25T04:17 | b65014 | gate[impl] | 0.1235.0 | 0 | premise of earlier answer wrong | corrected premise | D
36 | 11-25T04:23 | b65014 | gate[impl] | 0.1235.0 | 105.4 | Check 22 blocks all gate-3 | hold pending upstream | D
37 | 11-25T06:49 | b65014 | gate[impl] | 0.1235.0 | 8.0 | reopen 5.9 series | reopen (rec) | C
38 | 11-25T08:11 | b65014 | gate[stories] | 0.1235.0 | 3.9 | reopen two series | both (rec) | C
39 | 11-25T08:31 | b65014 | gate[impl] | 0.1235.0 | 176.3 | strategy pass-3 cap | repair once more (rec) | C
40 | 11-25T11:31 | b65014 | gate[handoff] | 0.1235.0 | 0.2 | handoff push, drop draft | drop+push (rec) | C
41 | 11-25T11:35 | b65014 | gate[handoff] | 0.1235.0 | 0.3 | pre-push blocks 5 paths | fix+push (rec) | C
42 | 11-25T13:29 | 94685f | update | 0.1235.0 | 0.1 | Check 33 arms conflict | take theirs (rec) | B
43 | 11-25T13:59 | 94685f | update | 0.1235.0 | 3.2 | merge PR #1375 | merge | B
44 | 11-25T15:07 | 0b604e | impl | 0.1241.0 | 16.4 | strategy resolution kind | CUT_SCOPE (rec) | C
45 | 11-25T16:27 | aaafe3 | gate[stories] | 0.1241.0 | 84.2 | HARD_BLOCK disposition | complaint: no recommendation | D
46 | 11-25T18:57 | aaafe3 | gate[impl] | 0.1241.0 | 1.5 | 3a waiver expired | "what waiver? stop" | A
47 | 11-25T19:08 | aaafe3 | gate[impl] | 0.1242.0 | 6.5 | 46 unpushed commits | "I did not direct a handoff" | E
48 | 11-25T19:16 | aaafe3 | gate[impl] | 0.1242.0 | 0.5 | same push, asked again | same pushback | E
49 | 11-25T23:59 | dafc0a | update | 0.1242.0 | 27.2 | merge PR #1378 | merge (rec) | B
50 | 11-26T01:53 | 263c22 | update | 0.1245.0 | 0.3 | which base for 1-line fix | current branch | D
51 | 11-26T04:17 | d624a9 | gate[impl] | 0.1250.0 | 0.8 | AC6 impossible at merge | re-scope AC6 | A
52 | 11-26T05:01 | d624a9 | gate[impl] | 0.1250.0 | 319.6 | 3a renewal; AC6 text | "I already ruled" | B
53 | 11-26T10:22 | d624a9 | gate[impl] | 0.1258.0 | 2.3 | 3a lifetime | "Are you kidding?" | B
54 | 11-26T16:34 | 4ad847 | update | 0.1259.0 | 11.9 | merge PR #1388 | merge | B
55 | 11-26T17:48 | 07b5aa | impl | 0.1259.0 | 0 | AC5 test must change | re-scope AC5 | B
56 | 11-27T01:05 | 53cd16 | update | 0.1271.0 | 2.1 | merge PR #1390 | merge | B
57 | 11-27T02:40 | 121993 | impl | 0.1273.0 | 15.7 | host memory, stop mlx-serve | free it (rec) | C
58 | 11-27T14:57 | e56cbc | impl | 0.1273.0 | 0.7 | headroom 10.5 < 21 GiB | "run regardless" | A
59 | 11-27T19:20 | e56cbc | gate[impl] | 0.1273.0 | 15.2 | 4-1 filename slug rejected | hold upstream | D
60 | 11-27T20:59 | e56cbc | gate[impl] | 0.1277.0 | 93.8 | Matic PoolManager missing | "why can't you figure it out?" | D
61 | 11-27T22:36 | e56cbc | gate[impl] | 0.1277.0 | 14.9 | settle PoolManager | derive (rec) | C
62 | 11-28T05:58 | c0afda | gate[impl] | 0.1277.0 | 537.0 | have you fired the PUTs? | "you fire the puts" | E
63 | 11-28T19:23 | c0afda | gate[impl] | 0.1277.0 | 1.6 | Base subgraph stuck | restart (non-rec) | A
64 | 11-28T20:19 | c0afda | gate[impl] | 0.1277.0 | 10.8 | 26 GiB suite, 15 free | "run it anyways" | B
65 | 11-28T20:36 | c0afda | gate[impl] | 0.1277.0 | 43.5 | recorder refuses override | change conventions | A
66 | 11-28T22:37 | c0afda | gate[impl] | 0.1277.0 | 13.8 | Check 22 dev not escalated | waive | B
67 | 11-29T05:49 | 666051 | gate[review] | 0.1281.0 | 426.4 | Check 915 on 4 main commits | widen exemption | A
68 | 11-29T14:17 | 666051 | deploy | 0.1281.0 | 1.1 | Rule 916 who fires 3 stacks | agent fires all | D
69 | 11-29T20:31 | 666051 | gate[retro] | 0.1281.0 | 3.1 | accept 4 mockup deviations | accept all | D
```

All 69 tool_results have `is_error` false.

## Part 3: how the 74.7 h is made

Extraction rerun: `extract_oplog.py` is `extract.py` plus one line that logs each operator-wait event. It ran at the same pin (`EXTRACT_WIN_END=2026-11-29T22:00:00Z`). Control: its per-sprint `segs.jsonl` `op_wait` totals match the reading for s323 (26.269 h) and s324 (83.532 h). Source: `opan.py` and `opan2.py`.

| Part of s324 operator wait | Hours |
|---|--:|
| Asks | 61.05 |
| Pause-flag spans (37) | 11.00 |
| End-of-turn waits ending in an operator prompt (23) | 11.48 |
| Extractor total | 83.53 |
| In update-only sessions, excluded by roll.txt | 8.88 |
| roll.txt (pipeline bucket) | 74.65 |

- Of the 74.65 h pipeline bucket, asks are 57.0 h, pauses 11.0 h and end-of-turn waits 6.66 h.
- Across eight sprints (s323 against s324):

| Sprint | Ask minutes |
|---|--:|
| s323 | 1,368 |
| s324 | 3,663 |

- The ask-count median is 8 min and the 13 asks over an hour hold 52.6 h.

**The ten longest waits** (local clock, UTC-5):

| Min | Kind | Local start to end | Session |
|--:|---|---|---|
| 537 | ask | 11-28 00:58 to 09:55 | c0afda |
| 490 | ask | 11-22 22:46 to 11-23 06:55 | 027749 |
| 450 | ask | 11-23 23:33 to 11-24 07:02 | 619297 |
| 431 | ask | 11-29 00:49 to 08:00 | 666051 |
| 363 | end-of-turn | 11-19 23:17 to 11-20 05:20 | 649262 |
| 320 | ask | 11-26 00:01 to 05:20 | d624a9 |
| 220 | pause | 11-28 10:23 to 14:03 | c0afda |
| 176 | ask | 11-25 03:31 to 06:27 | b65014 |
| 142 | ask | 11-21 10:52 to 13:14 | b769bd |
| 130 | ask | 11-23 18:17 to 20:27 | 619297 |

**Overnight and multi-hour absence:**
- 15 spans run over an hour (62.4 h).
- 6 of them cross local 03:00 (43.2 h): 5 asks plus the 363-min end-of-turn wait that is the artifact.
- 7 spans run over 3 h (46.8 h).

**Lane-idle share:**

| Sprint | LANE-IDLE |
|---|--:|
| s317 | 97.2% |
| s318 | 96.4% |
| s319 | 94.3% |
| s320 | 96.9% |
| s321 | 93.7% |
| s322 | 96.1% |
| s323 | 88.4% |
| s324 | 98.2% (3,597 of 3,663 min) |

- The `ask_split.py` output is `ask_split.out` here, run on the s324 window.
- The same-session scoping does not manufacture this. `opan3.py` took the union of every subagent's active time across all of graph (66 of 3,663 ask-minutes). It also checked other lead sessions (0 min).
- Control: the any-subagent figure is non-zero, so the detector can fire. I did not run a control on the other-lead check. A zero there is a count, not a proven absence.

**Artifacts, as a separate row, not a replacement:**

| Item | Hours |
|---|--:|
| roll.txt operator wait | 74.65 |
| minus the 363-min tail of s323's retro session | 6.04 |
| minus lead records inside pause spans (gaps of 300 s or less, 140.5 min) | 2.34 |
| Artifact-removed figure | 66.3 |

- The 363-min tail runs from the s323 edge to the operator's next prompt at 11-20 05:20 local. It is a handoff gap by construction and falls in s324 only because the edge is that session's last record.
- The 2.34 h is the lead working inside a pause span.
- Checked and not an artifact:
  - No pause flag was left uncleared. A span is charged only when a prompt in the same sprint ends it.
  - No ask was answered in another session. All 69 pairings are in-session, and no other lead was active in any ask.
  - Update-only sessions are already outside the 74.65 h.
  - The `eta?`, `done?`, `status?` and `you stalled` prompts (95 min) are all in update-only sessions, so they are outside the figure too.

## Part 4: what was built, and the effect

I could not fully verify one claim: the record's absence is read from git history in the graph checkout, not from a live file. `git log --all` shows `scripts/ai-dlc/standing-rulings.sh` and the schema added by the 0.1194.0 pull, but 0 commits for `_bmad-output/operator-standing-rulings.md`, and the file is absent from the tree. Control: the script file's log is non-empty, and `ai-dlc-standing-rulings` appears once in graph's `.claude/settings.json`.

| Item | Where in `core/` | Installed in graph | s324 effect |
|---|---|---|---|
| Standing-rulings record, hook denial, premise evidence, fix-forward asks dropped | `core/scripts/standing-rulings.sh`, `core/hooks/ai-dlc-standing-rulings.sh`, `core/schemas/operator-standing-rulings.json`, `core/skills/ai-dlc/rule-bodies/rule-11.md:107-113` and `:183`, `core/skills/ai-dlc/steps/deploy-validate.md:629-635`. Release 0.1194.0. | Pull #1354, 2026-11-21T00:58:34Z. Asks #1 to #8 (21.7 min) predate it. | 0 asks answered from the record. |
| Proceed on a marked recommendation (`DP-324-n` block) | `core/skills/ai-dlc/rule-bodies/rule-11.md:217`. 0.1194.0, and 0.1171.0 for the "decided on the lead's recommendation" rule. | Same pull for 0.1194.0. 0.1171.0 was installed before s324. | 0 blocks: `ask_split` ROUTE-A column 0 of 69, and `DP-324` found in 0 records (control: `DECISION PENDING` appears 8 times). |
| Dispatch-then-ask | `core/skills/ai-dlc/rule-bodies/rule-11.md:201`. Releases 0.1092.0, 0.1145.0, 0.1171.0. | Before s324 (graph was at 0.1174.0). | DISPATCHED-AT-ASK 14 of 69 (20.3%, s323 34.2%). ADJ-DISPATCH 1 of 69 (1.4%, s323 5.3%). Held-at-ask 0. Drained-at-ask 4. |
| Hold a lane's question while others advance (BL-841) | `core/skills/ai-dlc/SKILL.md`, release 0.968.0. | Before s324. | 14 of 69 ask texts contain the word "lane". 12 name lanes that continue or are held (s323: 0 of 38, same grammar). Those asks are 1,124 min, of which 1,108 are lane-idle. |
| Held-label check (BL-1186) | `CHANGELOG.md:959`, release 0.1199.0. | 0.1201.0, 2026-11-21 13:52 local. | At s324 close it reads 8 labels, 0 backed. It does not touch asks. 1 ask (#1, pre-install) concerned it. |
| Premise evidence (`path:line` per factual premise) | `core/skills/ai-dlc/rule-bodies/rule-11.md:183`, 0.1194.0. | Same pull. | 3 of 69 ask texts carry one (s323: 9 of 38, without the rule). Mechanical regex count only. |

- The graph standing-rulings record was never created. That graph is meant to hold "three proposal asks per family" in the first place is why the engine ships the record empty.
- **Asks that held a lane.** `ask_split` HELD-AT-ASK is 0 of 69, with 4 races. A race means the notice was enqueued after the ask's response began.
- **Go-ahead asks, by install moment:**
  - **Merge asks.** 9 total: #4 and #5 before the install, #13, #14, #15, #43, #49, #54, #56 after it.
    - 8 are reconcile PRs (the update skill's own merges).
    - #14 is graph's PR #1363, a refactor, which is the nearest to a fix-forward ask.
    - 0 are the sprint-PR merge.
  - **Push asks.** 5, all after the install: #29, #40, #41, #47, #48. All were demanded by the handoff guard or the pre-push hook, not by deploy-validate.
  - **Sprint-PR merge.** The sprint PR #1396 merged 2026-11-29T14:07Z with no `AskUserQuestion`. The approval was a pause prompt "deploy approved" at 13:56Z, a 12-minute wait.
  - **Prose go-ahead prompts.** 5 more reconcile-PR merge approvals came as pause prompts ("merge it", "merge is approved").
  - **Fix-forward.** The release says graph's fix-forward asks stay until graph rules on its own Check 929, so a surviving fix-forward ask is expected, not a defect.
- **Standing-ruling candidates for asks that were still asked.** Class B above lists them. Named rulings that existed in graph's record at the time:
  - **The operator's merge approvals.** Quoted in the question text itself: #4 "merge is approved when ready" (11-20), #13 "merges are approved for this session", #15 "all merges in this session are pre-approved". Prompts #10, #15, #16, #24 repeat it. Of the 9 AskUserQuestion merge asks, 6 name an earlier approval in the question text.
  - **Override-drift "readopt".** 20 prior answers, 8 of them "Readopt (Recommended)", regex floor.
  - **Check 22 waiver.** 31 prior question lines.
  - **Rule 11(a)(i), decide when a source settles it.** #60, "why can't you figure it out", is the clearest case. The follow-up #61 derived the address from the subgraph.
  - **s324's own repeats.** #55 repeats the #51 pattern. #52 and #53 repeat the operator's own earlier 3a ruling. #58 and #64 repeat "run it regardless". #8, #11 and #12 are the same conflict digest.

## Part 5: opportunities

1. **Notification share (a decision for the operator, new evidence).** 16 asks waited over 30 min (3,284 min). In 12 of them (2,489 min, 41.5 h) no operator event appeared in any project, human prompt or ask answer, before the answer itself. So in each the answer was the first sign of the operator's return.
   - 747 of those minutes (12.5 h) fall 07:00 to 23:00 local. 1,781 min (29.7 h) fall 23:00 to 07:00.
   - An upper bound on what a push on a pending ask could address is the waking-hours share: 12.5 h, 17% of 74.7 h or 20% of ask minutes. The night share is addressable only if the operator wants to be woken, and reachability is unknown.
   - Source: `opan2.py`. Operator events are non-sidechain human prompts in any `~/.claude/projects` file, plus ask answers.
   - This is stated as a decision for them. I do not recommend for or against their 2026-11-20 choice.
2. **Create the standing-rulings record rows.** 22 class-B asks (644 min) are repeats. The hook cannot fire with no rows. Only the operator can approve rows, so this is a filing, not a build.
3. **Mark a recommendation on every ask.** 30 asks (2,337 min, 64% of ask minutes) had none. The runbook's own pattern ("took the marked recommendation") was the fastest class, 24 asks averaging 44 min. The cheap fix is the ask-writing rule, not a hook.
4. **Proceed-and-report on bounded, reversible actions.** Candidates among class C and D: #32's SSM-session cleanup, #31 re-open, #57 free memory, #44 CUT_SCOPE, #40 and #41 push after hook fix. These are reversible and rec-marked. The 0 `DP-324` blocks show route A was not used, and it is already built.
5. **Merge asks.** 9 reconcile-PR merge asks, 6 quoting an earlier approval, plus 5 prose approvals. Given operator-ruled "merges are pre-approved", a reconcile-PR merge approval is one the update skill need not ask. This needs the operator's call on the update skill, since I found no engine text mandating it.
6. **Batch at step boundaries.** The prior reader measured this as 11 min and not worth building. The s324 data does not contradict that: the long asks (537, 490, 450, 431 min) were sequential, each arising from the previous answer.
7. **Stop blocking lanes that do not depend on the ask.** 12 asks named lanes that continue. The any-subagent measure shows only 1.8% of ask-minutes had a subagent running. That is measured idleness, not proof that ready work existed, which a transcript cannot show.

## Not measured, and whether it was available

- Whether the operator was awake or reachable during any wait. Not available from transcripts.
- The s323 hand classes were not re-derived; the per-ask s323 table was available but not classified.
- My A to E classes are my reading of question and answer text, with `fam.py` regex counts as floors or ceilings. Not independently adjudicated.
- Operator events from outside `~/.claude/projects` (phone, chat apps) are invisible, so "absent" is an upper bound.
- Whether any ask was a `DECISION PENDING` block under a different spelling. `DP-324` and `DECISION PENDING` both found 0 real blocks, with a positive control on the second.

Files are in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-asks.hxydSK`:
- `extract_oplog.py`: patched `extract.py` that logs each operator-wait event to `ex/oplog.jsonl`.
- `ask_split.out`: `ask_split.py` output on the s324 window.
- `opan.py`: the by-class decomposition, ten longest and overnight spans, written to `opan.out`.
- `opan2.py`: roll-bucket split, union, presence and notification analysis, written to `opan2.out`.
- `opan3.py`: cross-session activity check, written to `opan3.out`.
- `dump324.py`: ask and prompt extraction into `asks.jsonl`.
- `view.py`: writes `asks_view.txt`.
- `sr_scan.py`, `sr_scan2.py`, `sr_ctx.py`: the standing-rulings and DP token scans.
- `fam.py`: the family counts against `operator-answers-history.md`.
- `build.py`, `final_table.py`: class totals and the 69-row `table_final.txt`.
- `nud.py`: the status-nudge join.
- `lane.py`, `lj.py`, `pl.py`: lane-naming and `path:line` counts.

<!-- message to team-lead 2026-11-29T22:35:31.845Z -->

hand-asks summary. Scratch: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-asks.hxydSK (README.txt; 69-row table in table_final.txt).
1) roll.txt 74.7 h = pipeline-bucket op wait (asks 57.0, pause spans 11.0, end-of-turn waits 6.66). Extractor total 83.53 h; the 8.88 h gap is update-only sessions roll.txt excludes (your 83.5 reproduces; my patched extract reruns match segs by control). Your four session figures reproduce (c0afda 14.4, 619297 10.0, 027749 8.3, 666051 7.2); per-day by wait-end date differs: 11-28 15.0, 11-29 13.2, 11-23 11.9, 11-24 11.2, 11-25 10.0.
2) Artifact row: 6.04 h is the tail of s323's retro session charged to s324 (handoff gap), plus 2.34 h lead records inside pause spans. 74.65 - 8.38 = 66.3 h. No pause left uncleared, no ask answered elsewhere.
3) 69 asks / 61.05 h; 13 over 1 h = 52.6 h; 5 overnight asks = 37.1 h. Lane-idle 98.2% (s323 88.4%); any subagent anywhere in graph active in only 66 of 3,663 ask-min.
4) Built vs used: standing-rulings record (0.1194.0, graph pull #1354 2026-11-21T00:58:34Z) never created: 0 uses, 0 proposals, 0 hook denials. 0 DP pending-decision blocks. Dispatch-then-ask ADJ 1/69 (1.4%) vs 9.5% bar. 12 ask texts name continuing lanes (s323: 0/38), waits still idle.
5) Classes (A/B/C/D/E): 7/22/24/13/3 asks; 479/644/1061/935/544 min. 30 asks (2,337 min) marked no recommendation. 9 merge asks (8 reconcile PRs, 0 sprint-PR); sprint PR approved by a prose prompt.
6) Notification: 12 asks over 30 min had no operator event anywhere before the answer = 41.5 h; 12.5 h of it falls 07-23 local (upper bound addressable), 29.7 h overnight. Decision for the operator, no recommendation.
No BLOCKER. Full findings follow in my final reply.

<!-- reply 2026-11-29T22:36:26.872Z -->

# hand-asks: operator wait in s324 (complete findings)

Operator wait in s324 is 74.7 h on the roll.txt reading, and 61.1 h of it is 69 `AskUserQuestion` calls. 41.5 h sits in 12 waits where no operator event appeared in any project until the answer. The 74.7 h includes 6.0 h that is a sprint-edge artifact. The fixes built for repeat asks were never exercised in s324: the standing-rulings record was never created in graph, and no pending-decision block was used.

## Summary

- Of the 74.7 h, 57.0 h is asks and 11.0 h is pause-flag spans (the lead stopped and waited for the operator's next prompt). The other 6.7 h is end-of-turn waits that end in an operator prompt.
- The extractor charges 83.5 h to s324. The other 8.9 h is in update-only sessions that roll.txt leaves out.
- The wait is concentrated. 13 asks over an hour make 52.6 h, and five of them were overnight (37.1 h).
- Nothing was running during the waits. Same-session lane-idle is 98.2%, the highest of s317 to s324. Counted across every subagent anywhere in graph, activity covers only 66 of 3,663 ask-minutes.
- The standing-rulings record was never created. The hook that denies repeat asks therefore never fired: 0 asks answered from it, 0 proposals, 0 denials.
- Proceeding on a marked recommendation was never used (0 pending-decision blocks). Dispatch-then-ask reads 1.4% adjacent dispatch against the 9.5% close bar.
- One thing moved: 12 ask texts now say which other lanes continue, against 0 of 38 in s323. The waits still read idle.
- Class split: 22 asks (644 min) repeat an earlier decision, 24 (1,061 min) took the marked recommendation, and 30 asks (2,337 min, 64% of ask minutes) marked no recommendation.

## Findings by tier

**DEFECT: the standing-rulings record cannot work as shipped.** The engine ships it empty and a row exists only after an operator answers a proposal. Graph made no proposals, so the 22 repeat asks went to the operator. No reproduction control failed: the script and schema were installed by pull #1354, so the record's absence is real, not a missed search.

**DEFECT: no recommendation on 30 of 69 asks (2,337 of 3,663 min).** The s323 share was 20 of 38 asks and 649 of 1,368 min.

**DEFECT: five overnight asks (37.1 h).** The operator's first sign of return was the answer itself.

**NOTE: premise-evidence rule.** Only 3 of 69 ask texts carry a `path:line` locator, against 9 of 38 in s323 before the rule shipped. This is a mechanical regex count.

**NOTE: one dead join.** In `nud.py` the prompt-text join initially matched 0 of 23 events, because the oplog uses the full session id and the dump uses 8 characters. After the fix it matched 20 of 23. The nudge figure comes from the fixed run.

## Verified against the timeline reader's inputs

- The four session totals reproduce: c0afda `gate-validation[implementation]` 14.4 h, 619297 stories-test-strategy 10.0 h, 027749 requirements 8.3 h, 666051 sprint-review gate 7.2 h (`sess.py`).
- Lead op_wait summed from segs.jsonl reproduces at 83.53 h.
- Per-day totals differ because mine key on the day each wait ends: 11-28 15.0, 11-29 13.2, 11-23 11.9, 11-24 11.2, 11-25 10.0. The 11-25 06:09Z gate-3 hold and the 03:07 to 03:31Z blocked push are asks #36/#37 and the 11-25 03:29Z prompt.

## 1. Asks by class

I did not use roll.txt's classes. My class rules, applied in this order:
- **E** is not a decision (hook-forced or status question).
- **B** repeats an earlier decision.
- **C** took the marked recommendation.
- **D** had no recommendation marked and the operator took the first option.
- **A** is everything else: the operator redirected or chose a non-first option.

| Class | s324 asks | s324 min | s323 asks | s323 min |
|---|--:|--:|--:|--:|
| A needed and unforeseeable | 7 | 479 | 17 | 562 |
| B same decision answered before | 22 | 644 | 10 | 381 |
| C took the marked recommendation | 24 | 1,061 | 6 | 327 |
| D no recommendation offered | 13 | 935 | 2 | 95 |
| E not a decision | 3 | 544 | 3 | 2 |
| Total | 69 | 3,663 | 38 | 1,368 |

The s323 column is the earlier reader's hand classes (section 7.2). I did not re-derive it, and its rules may differ from mine. A same-rule comparison from the option labels alone:

| Option-label reading | s324 asks | s324 min | s323 asks | s323 min |
|---|--:|--:|--:|--:|
| all questions took the marked recommendation | 30 | 1,252 | 13 | 499 |
| some questions took it | 3 | 9 | 4 | 218 |
| recommendation marked but not taken | 6 | 65 | 1 | 1 |
| no recommendation marked | 30 | 2,337 | 20 | 649 |

- The 3 class-E asks are #47 and #48 (the Stop hook demanding a push the operator never asked for) and #62 (537 min, a status question, "have you fired the PUTs?").
- The 22 class-B asks:
  - 8 merge-confirmation asks (#4, 5, 13, 14, 15, 43, 49, 54, 56 minus one counted under another class; see the table).
  - 7 override and conflict-hunk asks: #2, 7, 8, 11, 12, 21, 42.
  - 3 Check 22 waiver asks and the 3a suppression-scope asks (#34, 52, 53, 66).
  - #55 and #64, which repeat #51 and #58.
- Regex floors against `operator-answers-history.md` before 2026-11-20 (`fam.py`):
  - Override and readopt: 20 prior answers, 8 of them "Readopt (Recommended)".
  - Check 22 and waiver: 31 prior question lines.
  - Merge-PR: 10 prior.
  - Conflict-hunk: 0 prior, so that family began this sprint.

## 2. The 69 asks

Engine is the version installed at ask time (UTC-5 commit times in `engine-timeline.txt`; asks #1 to #8 use the 11-20 pull log). Wait is in minutes. The same table is in `table_final.txt`.

```
# | UTC start | sess | step | engine | wait | ask | answer | class
1 | 11-20T11:18 | 4a8191 | update | 0.1174.0 | 2 | pytest workers, CLAUDE.md move, hold audit | 2 recs taken; "ask ai-dlc and proceed" | C
2 | 11-20T18:33 | a13456 | update | 0.1177->0.1189 in flight | 0.3 | 4 override-drift rows | readopt x4 (rec) | B
3 | 11-20T18:34 | a13456 | update | same | 0.3 | 2 LC-E4 verdicts | both rec | C
4 | 11-20T19:43 | a13456 | update | same | 0 | merge reconcile PR #1345 | merge now | B
5 | 11-20T20:14 | acc779 | update | 0.1189.0 | 0.4 | merge reconcile PR #1346 | merge now (rec) | B
6 | 11-20T23:20 | 422c89 | update | 0.1190->0.1195 pulls | 1.8 | 4 swept state files in PR | keep out (rec) | C
7 | 11-20T23:32 | 422c89 | update | same | 9.9 | retro override sections | rebase on core (rec) | B
8 | 11-20T23:54 | 422c89 | update | same | 6.9 | same hunks, digest required | rebase (rec) | B
9 | 11-21T01:36 | 5ccc89 | route | 0.1195.0 | 4.1 | confirm s324 scope | confirm | D
10 | 11-21T02:27 | 5ccc89 | carry-over | 0.1195.0 | 0 | item 2 premise false, layers | both layers | A
11 | 11-21T15:52 | b769bd | update | 0.1202.0 | 142.3 | one retro-override hunk | take core (rec) | B
12 | 11-21T18:16 | b769bd | update | 0.1217.0 | 0.2 | re-issued same conflict | confirm (rec) | B
13 | 11-21T20:12 | 498607 | update | 0.1217.0 | 15.2 | merge PR #1362 | merge | B
14 | 11-21T20:38 | 498607 | update | 0.1217.0 | 0.1 | merge PR #1363 refactor | merge | B
15 | 11-22T14:37 | af1be0 | update | 0.1221.0 | 25.2 | merge PR #1368 | merge now | B
16 | 11-22T23:05 | 027749 | gate[co-eval] | 0.1232.0 | 119.6 | Check 33 nonce, NOT-YET-AUTHORED | authorize | D
17 | 11-23T01:08 | 027749 | gate[co-eval] | 0.1232.0 | 8.5 | gate-run path for Check 33 | align 33 to 29 | D
18 | 11-23T02:18 | 027749 | requirements | 0.1232.0 | 3.8 | HODL direction; byte-pin | sell ETH (rec); re-scope | C
19 | 11-23T02:40 | 027749 | requirements | 0.1232.0 | 3.8 | D-5 keys, D-6, pinned items | rec + first options | C
20 | 11-23T03:46 | 027749 | requirements | 0.1232.0 | 489.8 | D-6 reach of removed defaults | HODL + gas defaults | D
21 | 11-23T14:44 | c95312 | update | 0.1235.0 | 12.7 | 3 dev-override hunks | keep ours + pointers (rec) | B
22 | 11-23T19:50 | 619297 | architecture | 0.1235.0 | 19.1 | review cap at pass 3 | one more repair (rec) | C
23 | 11-23T21:25 | 619297 | gate[arch] | 0.1235.0 | 0.5 | Check 29 stalled | final repair (rec) | C
24 | 11-23T21:44 | 619297 | architecture | 0.1235.0 | 1.2 | gate pass 4 | dedup + pass 5 (rec) | C
25 | 11-23T22:06 | 619297 | architecture | 0.1235.0 | 46.0 | gate pass 5 | grader fix (rec) | C
26 | 11-23T23:17 | 619297 | stories-test | 0.1235.0 | 129.6 | how 2 carry-over items close | both rec | C
27 | 11-24T01:37 | 619297 | stories-test | 0.1235.0 | 15.0 | preflight pool scope; quote=sim | both rec | C
28 | 11-24T04:33 | 619297 | stories-test | 0.1235.0 | 449.8 | lane-join failed, hand-assembly | approve (rec) | C
29 | 11-24T12:28 | 619297 | handoff | 0.1235.0 | 21.1 | handoff push blocked by hook | rename (rec) | C
30 | 11-24T14:51 | a8a5d2 | stories-test | 0.1235.0 | 0 | AD-19 order; roll owner; wallet | first option x3 | D
31 | 11-24T18:13 | a8a5d2 | stories-test | 0.1235.0 | 9.4 | re-open Remove-button story | re-open (rec) | C
32 | 11-24T21:53 | a8a5d2 | impl | 0.1235.0 | 32.7 | dead alerts; 4.1 counters; SSM | all rec | C
33 | 11-25T00:47 | a8a5d2 | impl | 0.1235.0 | 77.6 | 5.9 merge vs the one deploy | merge first (rec) | C
34 | 11-25T04:04 | b65014 | gate[impl] | 0.1235.0 | 0 | Check 22 undeclared role | OVERRIDDEN waiver | B
35 | 11-25T04:17 | b65014 | gate[impl] | 0.1235.0 | 0 | premise of earlier answer wrong | corrected premise | D
36 | 11-25T04:23 | b65014 | gate[impl] | 0.1235.0 | 105.4 | Check 22 blocks all gate-3 | hold pending upstream | D
37 | 11-25T06:49 | b65014 | gate[impl] | 0.1235.0 | 8.0 | reopen 5.9 series | reopen (rec) | C
38 | 11-25T08:11 | b65014 | gate[stories] | 0.1235.0 | 3.9 | reopen two series | both (rec) | C
39 | 11-25T08:31 | b65014 | gate[impl] | 0.1235.0 | 176.3 | strategy pass-3 cap | repair once more (rec) | C
40 | 11-25T11:31 | b65014 | gate[handoff] | 0.1235.0 | 0.2 | handoff push, drop draft | drop+push (rec) | C
41 | 11-25T11:35 | b65014 | gate[handoff] | 0.1235.0 | 0.3 | pre-push blocks 5 paths | fix+push (rec) | C
42 | 11-25T13:29 | 94685f | update | 0.1235.0 | 0.1 | Check 33 arms conflict | take theirs (rec) | B
43 | 11-25T13:59 | 94685f | update | 0.1235.0 | 3.2 | merge PR #1375 | merge | B
44 | 11-25T15:07 | 0b604e | impl | 0.1241.0 | 16.4 | strategy resolution kind | CUT_SCOPE (rec) | C
45 | 11-25T16:27 | aaafe3 | gate[stories] | 0.1241.0 | 84.2 | HARD_BLOCK disposition | complaint: no recommendation | D
46 | 11-25T18:57 | aaafe3 | gate[impl] | 0.1241.0 | 1.5 | 3a waiver expired | "what waiver? stop" | A
47 | 11-25T19:08 | aaafe3 | gate[impl] | 0.1242.0 | 6.5 | 46 unpushed commits | "I did not direct a handoff" | E
48 | 11-25T19:16 | aaafe3 | gate[impl] | 0.1242.0 | 0.5 | same push, asked again | same pushback | E
49 | 11-25T23:59 | dafc0a | update | 0.1242.0 | 27.2 | merge PR #1378 | merge (rec) | B
50 | 11-26T01:53 | 263c22 | update | 0.1245.0 | 0.3 | which base for 1-line fix | current branch | D
51 | 11-26T04:17 | d624a9 | gate[impl] | 0.1250.0 | 0.8 | AC6 impossible at merge | re-scope AC6 | A
52 | 11-26T05:01 | d624a9 | gate[impl] | 0.1250.0 | 319.6 | 3a renewal; AC6 text | "I already ruled" | B
53 | 11-26T10:22 | d624a9 | gate[impl] | 0.1258.0 | 2.3 | 3a lifetime | "Are you kidding?" | B
54 | 11-26T16:34 | 4ad847 | update | 0.1259.0 | 11.9 | merge PR #1388 | merge | B
55 | 11-26T17:48 | 07b5aa | impl | 0.1259.0 | 0 | AC5 test must change | re-scope AC5 | B
56 | 11-27T01:05 | 53cd16 | update | 0.1271.0 | 2.1 | merge PR #1390 | merge | B
57 | 11-27T02:40 | 121993 | impl | 0.1273.0 | 15.7 | host memory, stop mlx-serve | free it (rec) | C
58 | 11-27T14:57 | e56cbc | impl | 0.1273.0 | 0.7 | headroom 10.5 < 21 GiB | "run regardless" | A
59 | 11-27T19:20 | e56cbc | gate[impl] | 0.1273.0 | 15.2 | 4-1 filename slug rejected | hold upstream | D
60 | 11-27T20:59 | e56cbc | gate[impl] | 0.1277.0 | 93.8 | Matic PoolManager missing | "why can't you figure it out?" | D
61 | 11-27T22:36 | e56cbc | gate[impl] | 0.1277.0 | 14.9 | settle PoolManager | derive (rec) | C
62 | 11-28T05:58 | c0afda | gate[impl] | 0.1277.0 | 537.0 | have you fired the PUTs? | "you fire the puts" | E
63 | 11-28T19:23 | c0afda | gate[impl] | 0.1277.0 | 1.6 | Base subgraph stuck | restart (non-rec) | A
64 | 11-28T20:19 | c0afda | gate[impl] | 0.1277.0 | 10.8 | 26 GiB suite, 15 free | "run it anyways" | B
65 | 11-28T20:36 | c0afda | gate[impl] | 0.1277.0 | 43.5 | recorder refuses override | change conventions | A
66 | 11-28T22:37 | c0afda | gate[impl] | 0.1277.0 | 13.8 | Check 22 dev not escalated | waive | B
67 | 11-29T05:49 | 666051 | gate[review] | 0.1281.0 | 426.4 | Check 915 on 4 main commits | widen exemption | A
68 | 11-29T14:17 | 666051 | deploy | 0.1281.0 | 1.1 | Rule 916 who fires 3 stacks | agent fires all | D
69 | 11-29T20:31 | 666051 | gate[retro] | 0.1281.0 | 3.1 | accept 4 mockup deviations | accept all | D
```

All 69 tool_results have `is_error` false.

## 3. How the 74.7 h is made

Extraction rerun: `extract_oplog.py` is `extract.py` plus one line that logs each operator-wait event, run at the same pin (`EXTRACT_WIN_END=2026-11-29T22:00:00Z`). Control: its per-sprint `segs.jsonl` `op_wait` totals match the reading for s323 (26.269 h) and s324 (83.532 h). Scripts: `opan.py`, `opan2.py`.

| Part of s324 operator wait | Hours |
|---|--:|
| Asks | 61.05 |
| Pause-flag spans (37) | 11.00 |
| End-of-turn waits ending in an operator prompt (23) | 11.48 |
| Extractor total | 83.53 |
| In update-only sessions, excluded by roll.txt | 8.88 |
| roll.txt (pipeline bucket) | 74.65 |

- The pipeline bucket is asks 57.0 h, pauses 11.0 h and end-of-turn waits 6.66 h.
- The ask-count median is 8 min, and the 13 asks over an hour hold 52.6 h.
- Ask minutes: 1,368 in s323, 3,663 in s324.

**The ten longest waits** (local clock, UTC-5):

| Min | Kind | Local start to end | Session |
|--:|---|---|---|
| 537 | ask | 11-28 00:58 to 09:55 | c0afda |
| 490 | ask | 11-22 22:46 to 11-23 06:55 | 027749 |
| 450 | ask | 11-23 23:33 to 11-24 07:02 | 619297 |
| 431 | ask | 11-29 00:49 to 08:00 | 666051 |
| 363 | end-of-turn | 11-19 23:17 to 11-20 05:20 | 649262 |
| 320 | ask | 11-26 00:01 to 05:20 | d624a9 |
| 220 | pause | 11-28 10:23 to 14:03 | c0afda |
| 176 | ask | 11-25 03:31 to 06:27 | b65014 |
| 142 | ask | 11-21 10:52 to 13:14 | b769bd |
| 130 | ask | 11-23 18:17 to 20:27 | 619297 |

**Overnight and multi-hour absence:**
- 15 spans run over an hour (62.4 h).
- 6 of them cross local 03:00 (43.2 h): 5 asks plus the 363-min end-of-turn wait that is the artifact.
- 7 spans run over 3 h (46.8 h).

**Lane-idle share** (`ask_split.py`, output in `ask_split.out`):

| Sprint | LANE-IDLE |
|---|--:|
| s317 | 97.2% |
| s318 | 96.4% |
| s319 | 94.3% |
| s320 | 96.9% |
| s321 | 93.7% |
| s322 | 96.1% |
| s323 | 88.4% |
| s324 | 98.2% (3,597 of 3,663 min) |

- The same-session scoping does not manufacture this. `opan3.py` took the union of every subagent's active time across all of graph (66 of 3,663 ask-minutes) and found 0 min of other lead sessions active during any ask.
- Control: the any-subagent figure is non-zero, so that detector can fire. I ran no control on the other-lead check, so its zero is a count, not a proven absence.

**Artifacts, as a separate row and not a replacement:**

| Item | Hours |
|---|--:|
| roll.txt operator wait | 74.65 |
| minus the 363-min tail of s323's retro session | 6.04 |
| minus lead records inside pause spans (gaps of 300 s or less, 140.5 min) | 2.34 |
| Artifact-removed figure | 66.3 |

- The 363-min tail runs from the s323 edge to the operator's next prompt. It is a handoff gap by construction and lands in s324 only because the edge is that session's last record.
- The 2.34 h is the lead working inside a pause span.
- Checked and not an artifact:
  - No pause flag was left uncleared. A span is charged only when a prompt in the same sprint ends it.
  - No ask was answered in another session.
  - Update-only sessions are already outside the 74.65 h.
  - The `eta?`, `done?`, `status?` and `you stalled` prompts (95 min) are all in update-only sessions, so they are outside the figure too.

## 4. What was built, and the effect

I read the record's absence from git history in the graph checkout. `git log --all` shows `scripts/ai-dlc/standing-rulings.sh` and the schema added by pull #1354, but 0 commits for `_bmad-output/operator-standing-rulings.md`, and the file is absent from the tree. Control: the script file's log is non-empty, and `ai-dlc-standing-rulings` appears once in graph's `.claude/settings.json`.

| Item | Where in `core/` | Installed in graph | s324 effect |
|---|---|---|---|
| Standing-rulings record, hook denial, premise evidence, fix-forward asks dropped | `core/scripts/standing-rulings.sh`, `core/hooks/ai-dlc-standing-rulings.sh`, `core/schemas/operator-standing-rulings.json`, `core/skills/ai-dlc/rule-bodies/rule-11.md:107-113` and `:183`, `core/skills/ai-dlc/steps/deploy-validate.md:629-635`. Release 0.1194.0. | Pull #1354, 2026-11-21T00:58:34Z. Asks #1 to #8 (21.7 min) predate it. | 0 asks answered from the record |
| Proceed on a marked recommendation (`DP-324-n` block) | `core/skills/ai-dlc/rule-bodies/rule-11.md:217`. 0.1194.0, and 0.1171.0 for the "decided on the lead's recommendation" rule. | Same pull for 0.1194.0. 0.1171.0 was installed before s324. | 0 blocks: `ask_split` ROUTE-A column 0 of 69, and `DP-324` found in 0 records (control: `DECISION PENDING` appears 8 times) |
| Dispatch-then-ask | `core/skills/ai-dlc/rule-bodies/rule-11.md:201`. Releases 0.1092.0, 0.1145.0, 0.1171.0. | Before s324 (graph was at 0.1174.0) | DISPATCHED-AT-ASK 14 of 69 (20.3%; s323 34.2%). ADJ-DISPATCH 1 of 69 (1.4%; s323 5.3%). Held-at-ask 0. Drained-at-ask 4. |
| Hold a lane's question while others advance (BL-841) | `core/skills/ai-dlc/SKILL.md`, release 0.968.0 | Before s324 | 14 of 69 ask texts contain "lane", and 12 name lanes that continue or are held (s323: 0 of 38, same grammar). Those asks are 1,124 min, of which 1,108 are lane-idle. |
| Held-label check (BL-1186) | `CHANGELOG.md:959`, release 0.1199.0 | 0.1201.0, 2026-11-21 13:52 local | At s324 close it reads 8 labels, 0 backed. It does not touch asks; 1 ask (#1, pre-install) concerned it. |
| Premise evidence (`path:line` per factual premise) | `core/skills/ai-dlc/rule-bodies/rule-11.md:183`, 0.1194.0 | Same pull | 3 of 69 ask texts carry one (s323: 9 of 38, without the rule). Mechanical regex count only. |

- The engine ships the standing-rulings record empty. A row appears only after the operator answers a proposal, and graph made none, so the hook had nothing to match.
- **Asks that held a lane.** `ask_split` HELD-AT-ASK is 0 of 69, with 4 races. A race means the notice was enqueued after the ask's response began.
- **Go-ahead asks, split by install moment:**
  - Merge asks: 9, with #4 and #5 before the install and #13, 14, 15, 43, 49, 54, 56 after it. 8 are reconcile PRs. #14 is graph's PR #1363, a refactor, and is the nearest to a fix-forward ask.
  - Sprint-PR merge: 0 asks. The sprint PR #1396 merged 2026-11-29T14:07Z with no `AskUserQuestion`. The approval was a pause prompt "deploy approved" at 13:56Z, a 12-minute wait.
  - Push asks: 5, all after the install (#29, 40, 41, 47, 48). All were demanded by the handoff guard or the pre-push hook, not by deploy-validate.
  - Prose go-ahead prompts: 5 more reconcile-PR merge approvals came as pause prompts ("merge it", "merge is approved").
  - The release notes say graph's fix-forward asks stay until graph rules on its own Check 929, so a surviving fix-forward ask is expected, not a defect.
- **Asks still asked that a ruling in graph's record could have answered** (class B above):
  - The operator's merge approvals. The question text itself quotes them: #4 "merge is approved when ready", #13 "merges are approved for this session", #15 "all merges in this session are pre-approved". Prompts at 11-22T22:26Z, 11-25T22:49Z, 11-26T01:24Z and 11-29T03:28Z repeat the approval. 6 of the 9 AskUserQuestion merge asks name an earlier approval in the question text.
  - Override-drift "readopt": 20 prior answers, 8 of them "Readopt (Recommended)", regex floor.
  - Check 22 waiver: 31 prior question lines.
  - Rule 11(a)(i), decide when a source settles it. #60 ("why can't you figure it out") is the clearest case, and #61 derived the address from the subgraph.
  - s324's own repeats: #55 repeats the #51 pattern, #52 and #53 repeat the operator's earlier 3a ruling, #58 and #64 repeat "run it regardless", and #8, #11 and #12 are the same conflict digest.

## 5. Opportunities

1. **Notification share (a decision for the operator, new evidence).** 16 asks waited over 30 min (3,284 min). In 12 of them (2,489 min, 41.5 h) no operator event appeared in any project, human prompt or ask answer, before the answer itself. So in each the answer was the first sign of the operator's return.
   - 747 of those minutes (12.5 h) fall 07:00 to 23:00 local. 1,781 min (29.7 h) fall 23:00 to 07:00.
   - The waking-hours share, 12.5 h, is an upper bound on what a push on a pending ask could address: 17% of 74.7 h, or 20% of ask minutes. The night share is addressable only if the operator wants to be woken, and reachability is unknown.
   - Source: `opan2.py`. Operator events are non-sidechain human prompts in any `~/.claude/projects` file, plus ask answers.
   - I do not recommend for or against the operator's 2026-11-20 choice.
2. **Create standing-rulings rows.** 22 class-B asks (644 min) repeat earlier decisions and the hook cannot fire with no rows. Only the operator can approve rows, so this is a filing, not a build.
3. **Mark a recommendation on every ask.** 30 asks (2,337 min, 64% of ask minutes) had none. The cheap fix is the ask-writing rule, not a hook.
4. **Proceed and report on bounded, reversible actions.** Candidates among the class C and D asks: #32's SSM-session cleanup, #31 re-open, #57 free memory, #44 CUT_SCOPE, and the #40 and #41 pushes after a hook fix. Route A is already built, and the 0 `DP-324` blocks show it went unused.
5. **Reconcile-PR merge asks.** There were 9 AskUserQuestion merge asks (6 quoting an earlier approval) plus 5 prose approvals. Given the operator's standing "merges are pre-approved" ruling, the update skill need not ask. This needs the operator's call, since I found no engine text mandating the ask.
6. **Batch at step boundaries.** The prior reader measured this at 11 min and did not propose it. The s324 data does not contradict that: the long asks (537, 490, 450, 431 min) were each triggered by the previous answer.
7. **Stop blocking lanes that do not depend on the ask.** 12 asks named lanes that continue, but only 1.8% of ask-minutes had any subagent running. That is measured idleness, not proof that ready work existed, which a transcript cannot show.

## Not measured, and whether it was available

- Whether the operator was awake or reachable during any wait. Not available from transcripts.
- The s323 per-ask classes: the s323 table was available but I did not classify it, so the s323 column comes from the earlier reader.
- My A to E classes are my reading of question and answer text, and the `fam.py` counts are regex floors or ceilings. Not independently adjudicated.
- Operator events from outside `~/.claude/projects` (phone, chat apps) are invisible, so "absent" is an upper bound.
- Whether any ask was a pending-decision block under a different spelling. `DP-324` and `DECISION PENDING` both found 0 real blocks, with a positive control on the second.

Files are in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-asks.hxydSK`:
- `README.txt`
- `extract_oplog.py`
- `ask_split.out`
- `dump324.py`
- `view.py`
- `opan.py`, `opan2.py`, `opan3.py`
- `sr_scan.py`, `sr_scan2.py`, `sr_ctx.py`
- `fam.py`
- `build.py`, `final_table.py`, `table_final.txt`
- `nud.py`
- `lane.py`, `lj.py`, `pl.py`
- `sess.py`
