<!-- message to team-lead 2026-12-23T06:39:34.962Z -->

INVENTORY 1/2: all seven plan entries are still live, and every built item of ranks 1-10 was in graph's engine for s327 planning.
Tree 32812dc6d (0.1368.0). HEAD line numbers below. "rel" = first release carrying the behaviour. P=script/hook enforces; T=step/rule prose only.

(c)/(d) FOR EVERY BUILT PLAN ITEM: rel <= 0.1350.0 unless marked. (d) byte compare of dist 4b24df9fa vs graph 7b64668ce over 49 touched paths (30 hooks/steps/scripts/dev.md plus all role files): 46 identical; 3 differ only in template placeholders filled (steps/deploy-validate.md 2 lines, team-roles/dev.md, qa.md ownership paths). rule-28.md also identical. So no DEFER. Graph has 8 override files (gate-validation check-5/20, retro ci-gates + domain-sections, sprint-review fix-and-re-validate, dev/qa bug-class-sweep, tea consumer-drift); by file name none replaces a plan item's section (bodies not read).

RANKS 1-10 (numbered work items)
BL-972 (live, backlog.md:2522)
10 P 0.1349.0 hooks/ai-dlc-ask-shape.sh:16,19,50 (premise/"No premise"; UNBADGED clearing 6 hits at 0.1342 -> 0). 
11 P+T 0.1349.0 rule-bodies/rule-11.md:249; wait-beat allowance in hooks/ai-dlc-continue.sh:1813,1839.
12 T only 0.1349.0 rule-11.md:180 ("answered before is decided"); ARM REPEAT hook NOT BUILT (PARTIAL: header equality caught 0 of 5 repeats).
13 P 0.1349.0 ai-dlc-continue.sh:2017 (blocks a lead-written pause with no operator action).
14 T 0.1349.0 steps/deploy-validate.md:891,893.
BL-1186 (live :2795)
15 closed on reading, no code: UNBLOCKED did print in both s325 holds (validate-held-stories.sh, since 0.1293.0); `| tail -3` cut it. The b285 "printed 0 times" row is wrong.
16 NOT BUILT (control: "Proceeds at" 2 hits in ai-dlc-continue.sh, "gateable" 0; that hook changed in 0.1344/49/54/59/62/66, none per PARTIALs for this).
17 engine P: gate_run.py:411 lead-rows 0.1348.0 (GATE_ARM support older, 0.1286.0). Graph half NOT DONE: GATE_ARM in graph extensions only in README.md (4 lines; gate_run.py 9).
18 NOT BUILT, T: implementation.md:524 "one gate 3 is open" (text since 0.1296.0). The 0.1348.0 CHANGELOG "overlapping gates are refused" is only across gate KINDS (bug-investigation vs implementation), not item 18.
19 P 0.1348.0 hooks/ai-dlc-listagents-poll.sh, registered in graph settings at 7b64668ce; follow-up adjusted 0.1359.0.
BL-819 (live :722), rel 0.1349.0 unless stated
24 T requirements.md:398 (adversary grades SPEC on Check 29 clauses 2,5,8). 25 NOT BUILT (measured: every shard holds changed lines). 26 half: brief sentence P/T gen-round-briefs.sh:152 built; PRECHECK TWIN line NOT BUILT. 27 P requirements-bookkeeping.sh:215-227. 28 T carry-over-evaluation.md:227; 29 T :231. 30a seats kept (requirements.md:388), not taken; 30b instrument. 31 P gate_run.py reminder_ops (:746), snapshot-update --help. 32 answered by existing handoff-run.sh commit/finish (0.1311.0), nothing new. 33a T steps/route.md:155 (file from 0.1289.0, read-through order removed per PARTIAL); 33b P retro-close.sh:6,107 LAND HOOK DIRT.
BL-1189 (live :3144), rel 0.1348.0 unless stated
14 P sprint-integration-check.sh:28,34 SUITE-VACUOUS/NOT-REGISTRY. 15 P hooks/ai-dlc-commit-inflight-guard.sh (0.1344.0). 16 P validate-held-stories.sh --gate-population :125. 17a P retro-close.sh:414 (rule-file audit); 17b P falsifiers :601; 17c NOT BUILT (graph's). 18a NOT BUILT (graph's seam); 18b T deploy-validate.md:232,567; 18c NOT BUILT (forbidden by graph's deploy-validate-push.md); 18d P deploy-validate-run.sh:301 pre-roll; 18e P :141 record-merge tree check. 19a P/T cut (deploy-validate-run "precheck" 4 -> 0, graph 0); 19b graph's.
BL-1190 (live :3242) item 6 NOT BUILT (records-only PARTIAL; control: HARD-LAYER-ADJUDICATION-MISSING still ai-dlc-update/SKILL.md:732,1025).
BL-1187 (live :3026)
8 P 0.1346.0 remediator+tea disallowedTools Skill (settings.json.template; graph settings at 7b64668ce; rendered agents on disk show "Skill, Agent", files dated 12-22 20:24 local, untracked). All 16 templated roles now disallow Skill; general-purpose unmanaged.
9 NOT BUILT ($14; removable about $6 + $4-8). 10 NOT BUILT (gaps cannot beat the 5-min expiry). 11 NOT BUILT, measure first. 12 one slice T 0.1346.0 (implementation.md 61,180->60,620 B, PERSIST-* glosses removed, diff read); rest not built.
BL-1265 (live :3374), analysis scripts under docs/analysis, not installed (column d n/a); all 0.1347.0:
13 ROLL_ADVISOR (s317-s318/scripts/analyze.py:57 and others); 14 ROLL_PRICE_FIX (spawns.py:17); 15 EXTRACT_ADVISOR_TOOL (s317-s320/scripts/extract.py:116); 16 LEAD_TIME_EDGES (s317-s322/scripts/lead_time.py:20); 17 EXTRACT_TYPED_RESUME (extract.py:123); 18 ROLL_PER_STORY_ROW (roll.py:93); 19 P/T: "After each `advisor`" record in 19 of 20 role files at HEAD and at graph 7b64668ce (installed). Keep/cut decision (d) NOT TAKEN.

S324 ROWS (section 4) NOT COVERED ABOVE
2b record NOT BUILT: _bmad-output/operator-standing-rulings.md 0 commits in graph (control operator-answers-history.md 301). Carrier BL-972 item 12.
2c built beyond prose: items 11 above. 
2d T only: steps/_gate-procedures.md:701 (graph same line; since 0.1295.0).
4a gates/*.arms unchanged 0.1342->HEAD; planning.arms still 10 judgment rows (control: script rows present, 31 non-comment lines). Carrier BL-819 item 11 (gate runner + one adjudicator, recorded built 0.1194.0); no open item for moving more off judgment.
4c gate-run arms prints lead rows (0.1348.0); graph extension GATE_ARM rows 0.
4d reading only; not re-checked further.
5d BUILT 0.1348.0 as BL-1189 18b.
5e covered for AskUserQuestion by the ask-shape hook (0.1349.0); no shape check on the prose checkpoint report. No live carrier.
5f NOT BUILT, no live carrier: "printed at entry|required steps" 0 in backlog and archive (control BL-1189 8 lines live). Weak zero: invented wording.
6b partly (handoff-run.sh); no open build item beyond 32. 7b/7d NOT BUILT (= BL-1190 item 6). 7e see size table (SKILL.md grew 575 B).
8f partly: rule-28.md:196 still sends wide rounds through a round-dispatcher, excluding requirements and carry-over (BL-1175 text); installed.
9b partly; escalated-role contract embed added 0.1352.0 (BL-1187 item 4, not in s327 planning).
9c not built beyond the slice; BL-1187 item 12.
9d the probe is in dispatch-story.sh behind AI_DLC_SUITE_ADMISSION_PROBE; graph settings.json does not declare it (0; control 16 disallowedTools lines). implementation.md:130 is description, inert on graph.
"Validators as producing step's last action": the b285 "Not built" is wrong as worded: step prose carries it (architecture.md:344, stories-test-strategy.md:846,848, requirements.md:242,415, discovery.md:250), T only, releases 0.1194.0 / 0.1299.0, installed; recorded as BL-819 item 12.
Dev handoff check: T only, team-roles/dev.md:312; no SubagentStop enforcer (the registered SubagentStop hooks are probe, inflight-row, context-sensor); lead re-runs the same arms at gate 1.
bug-investigation fixed path: FIXED 0.1352.0 (BL-1349), now bug-analysis-oneshot-<bug-slug>.md (:162). s327 planning at 7b64668ce ran the OLD text (:124 bug-analysis-adversarial.md).

<!-- message to team-lead 2026-12-23T06:39:50.649Z -->

INVENTORY 2/2: releases, what is still not built, step sizes.

RELEASES in 2b7522bff..32812dc6d = 30 commits (26 versions 0.1343-0.1368 + 4 unversioned). One primary class per commit (rule: the CHANGELOG/subject headline; a bundle takes its predominant content):
- Pipeline-efficiency 4: 0.1346 (remediator/tea skills list: every such seat; implementation step lines), 0.1347 (gate overlap hold 300 s->15 s: gates; advisor outcome record), 0.1348 (implementation gate 3, sprint review/retro/deploy scripts, ListAgents), 0.1349 (asks, requirements/carry-over, gates/resume/retro close).
- Consumer correctness 15: 0.1343, 0.1344, 0.1351, 0.1352, 0.1354, 0.1355, 0.1356, 0.1358, 0.1359, 0.1360, 0.1361, 0.1362, 0.1363, 0.1365, 0.1366.
- Internal 11: 0.1345, 0.1350, 0.1353, 0.1357, 0.1364, 0.1367, 0.1368, 841ec0b49, 7892ad812, f56c23060, 32812dc6d.
Efficiency content inside fix releases: 0.1343 (records-only gate-1 re-run no longer defers persist), 0.1344 (no commit during repair wave), 0.1358 (gate 3 waits for QA freeze; comment edit no longer voids gate 2), 0.1359 (snapshot walk cost at snapshot write/gate close; lead may background retro close and integration check; ListAgents), 0.1352 (escalated roles embed base contract).
(Previous range: 24/30/7 of 61.)

BATCH 286 vs s327 DEFECTS (graph install time from .ai-dlc-version on the sprint branch)
0.1351 (installed 12-22T18:31Z): 7 PCs: GATE-PASSED-IDEMPOTENCE(BL-1345), COMMIT-INFLIGHT-GUARD(1346), CARRY-OVER-EVAL-UNBADGED(1347), SPEC-JOIN-LR-CAP(1348), GEN-ROUND-BRIEFS-REFUSES-SUBJECT(1337), GEN-ROUND-BRIEFS-MARK(1338), MERGE-ADVERSARIAL-CROSS-DIR(1339).
0.1352 (21:52Z): no S327 PC; BL-1349 bug-analysis overwrite; BL-1187 item 4.
0.1354 (21:52Z): 5 PCs: CAP-DENY(1344), CONVERGENCE-SERIES-GLOB(1343), KEEP-SECTIONS-LANE-JOIN(1340), SERIAL-OPENER(1341), SERIAL-REPAIR-ROUND(1342); plus BL-1350.
0.1355 BL-1274 (consumer without layer dirs); 0.1356 BL-1356 (shipped test).
0.1358 (23:49Z): BL-1186 freeze items; BL-1352 misnamed shard dir (entry says found reading graph s321).
0.1359 (23:49Z): BL-1354 context-mode truncated reads, BL-1351, BL-1357, BL-974, BL-819, BL-1186.
0.1360 (12-23T01:27Z): BL-1358 stalled-teammate false report, BL-1361 look.sh gate.
0.1361 (01:27Z): PC PULL-ASK-LEDGER (BL-1355, still live :3582 PARTIAL v0.1361.0, item 8 open). 0.1362 (01:27Z): BL-1353 state dir.
0.1363 (03:10Z via 0.1364) BL-1362 flags; 0.1365 (03:56Z, last reconcile 04:54Z) BL-1351 submodule push.
Graph's last reconcile records commit 7892ad81, so it includes that unversioned commit. NOT installed: 0.1366, 0.1367, 0.1368, f56c23060, 32812dc6d. 
So 13 of 14 real S327 push candidates are answered and installed; UNANSWERED: PC-S327-VALIDATOR-QUOTE-BLIND-METACHAR-BAN (filed 12-23T05:47Z, no backlog or CHANGELOG mention). Excluded from the 14: PC-S327-FENCE-DRIFT (an example string inside a finding) and APPLY-SH-PRESCRIBES (filed 2026-08 at engine 0.327.0, not sprint 327).
s327 planning (0.1350.0, 05:16Z 12-13 to 18:31Z 12-22) therefore ran WITHOUT all of the above.

STILL NOT BUILT, by previous upper bound | later measured figure | carrier (all live in docs/backlog.md)
Engine could build:
- 1190.6 adjudication rows by driver: 4.5 h | refused applies total 27.0 min | BL-1190 :3242
- 1186.16 gate from dev handoff: 3.6 h | 0 h calendar | BL-1186 :2795
- 1186.18 gate-3 serial rule: 1.5 h | 0 h on binding chain | BL-1186
- 972.12 ARM REPEAT / standing-ruling record: 3.32 h | arm catches 0 of 5 | BL-972 :2522
- 1265 decision (d) keep/cut advisor: 4.06 h, $577 | instrument built, decision owed | BL-1265 :3374
- 819.26 twin PRECHECK: 17 min | fires on 23-57% of C (cut text), not built | BL-819 :722
- 1187.10 $27 (net cost) , 1187.9 $14 (about $6+$4-8 removable, no enforcer), 1187.12 unsized, 819.25 $80 near 0 h ($0 at shard grain, loses a finding) | BL-1187 :3026 / BL-819
- 5f, 5e prose-report shape: no figure, no live carrier.
Measure first: 1187.11 sonnet read seat $14 | at most ~$21, no quality data.
Graph's own (operator): 18c <=1.3 h; 18a 94.6 min; 1186.17 GATE_ARM rows ~2 h chain; 17c 20 min; 19b 0 h.
Partial PARTIAL entries also still owe an outcome on a sprint running 0.1348.0+.

STEP FILE BYTES (2b7522bff 0.1342 -> 4b24df9fa 0.1350 -> 32812dc6d; 23 step files at all three)
steps total 961,992 -> 971,235 (+9,243) -> 980,533 (+9,298)
_dispatch-protocol 24084/24084/24203; _gate-procedures 168165/167793/173174 (+5381 after 1350); architecture 22268 flat; artifact-consolidation 11056/11215/11215; bug-investigation 18565/18625/21527 (+2902); carry-over-evaluation 23730/25231/25193; codebase-inventory 3444; deep-codebase 3674; deploy-validate 64840/67409/67562; discovery 16291; doc-reconciliation 2860; doc-repair-backfill 3033; gate-validation 260108/262701/262945; handoff 11984/12318/12318; implementation 61049/60838/61216 (cut outgrown); requirements 37718/38113/38113; research-requirements 8827; retro 90493/92752/92737; route-fresh-start 37387/37530/37712; route 16892/16921/16913; sprint-review 12988/12433/12433; stories-test-strategy 58787/59126/59126; ui-direction 3749.
ai-dlc-update/SKILL.md 132144/132719/132719; ai-dlc/SKILL.md 39865/40644/40644.

Scripts: /private/tmp/claude-501/s/993211726063/scratchpad/inventory.lCRGVe/ (README.txt lists them; kept, ~212 KB; no worktrees made). No write to the repo or graph.

<!-- reply 2026-12-23T06:39:55.734Z -->

The full inventory went to `team-lead` in two messages.

**Headline results** (ai-dlc tree at `32812dc6d`; graph read only):

- **Built items in ranks 1 to 10:** all shipped at 0.1349.0 or earlier and were in graph's engine for s327 planning. The files compared at `7b64668ce` match the 0.1350.0 distribution except for filled template placeholders.
- **Releases, 30 commits:** 4 pipeline-efficiency changes, 15 consumer correctness fixes and 11 internal. Several of the fix releases also carry some efficiency content.
- **s327 push candidates:** 13 of 14 are answered and installed. The quote-blind metachar ban one is still unanswered.
- **Releases not installed in graph:** 0.1366.0 to 0.1368.0, `f56c23060` and `32812dc6d`.
- **Largest items still not built:**
  - Adjudication rows written by the driver (BL-1190 item 6). The earlier upper bound was 4.5 h, but the refused applies later measured 27.0 min.
  - Starting the gate from the dev's handoff (BL-1186 item 16). The upper bound was 3.6 h, with 0 h of calendar effect measured.
- **Step files:** they grew by 9,243 B up to 0.1350.0 and by another 9,298 B since.

My scripts are in `/private/tmp/claude-501/s/993211726063/scratchpad/inventory.lCRGVe/`. I wrote nothing to the repo or to graph.
