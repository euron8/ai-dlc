<!-- reply 2026-11-29T22:25:27.300Z -->

**Summary**
- All seven entries are open or partial. Only BL-975 is closed (LANDED 0.1201.0, "requirements fell"). Almost every built item is in a release that reached graph at 0.1189.0 or later.
- Every release named below exists as a commit on origin/main (control: 0.1281.0 resolves; a fake version returns 0). The code anchors were opened at the tip, with `wait-for-deliverable.sh` as control token (18 hits against 0 for a never-present token).
- Withdrawn or removed: the BL-538 hook (retired 0.928.0), the BL-716 ADJUDICATE deal and the BL-974 term 9 (both removed 0.1261.0), and BL-819 item 19 (dropped by operator ruling). The retired hook and the removed ADJUDICATE deal were both once built.

All paths are under `core/`. An engine column of `<=0.1174` means already on graph at the start of s324. Otherwise it reads reconcile / self-update. `installed.py` printed no self-update line for 0.1261.0 and later. Counts are from the tip. Items 11, 12, 14, 15 and 20 are claimed by the entry and I did not open their code.

| Change | Entry + item | Status | Release, sha, code anchor | First graph engine | Precondition |
|---|---|---|---|---|---|
| Prose: lead takes no turn for a notification an armed beat covers | 538 p1 | BUILT | 0.794.0 8aab009d7 | <=0.1174 | none |
| Hook that blocks a hand-back while a beat is armed | 538 p2 | WITHDRAWN | Added 0.879.0 c2991da15, retired 0.928.0 508062b5b. `core/hooks/ai-dlc-hookwake.sh` is absent. The `hookwake` fixture dir is absent (0 hits); `foreground-budget-deny` is present (1). | <=0.1174 | none |
| Round-dispatcher for wide adversarial, elicitation and party rounds | 538 | BUILT | 0.1000.0 1809d8589. `steps/_dispatch-protocol.md:252` "Round-dispatcher brief". `rule-bodies/rule-28.md:14` | <=0.1174 | none |
| Party seats as per-seat spawns, plus `mark_file` on the spawn-ledger row | 538 | BUILT | 0.1000.0. `hooks/ai-dlc-dispatch-guard.sh:1842` | <=0.1174 | none |
| Sharded repair round may be dispatcher-run (option A); join unfolds a dispatcher's members | 538 | BUILT | 0.1155.0 375e2e177. `scripts/join-remediator-shards.sh:2783` FOLD_WHY, `:2850` "round member". `steps/_dispatch-protocol.md:313` | <=0.1174 | none |
| Adversarial pass of 2+ members IS dispatcher-run (option B) | 538 | BUILT | 0.1163.0 eba0dcd93. `rule-bodies/rule-28.md:198` | <=0.1174 | none |
| Foreground wait for own jobs (option C) in four role files and the POLL remedy | 538 | BUILT | 0.1163.0. `team-roles/dev.md:406`, `qa.md:419`, `code-reviewer.md:526`, `protected-path-editor.md:121`. `hooks/ai-dlc-foreground-budget.sh:440` | <=0.1174 | graph's own `overrides/team-roles__qa__bug-class-sweep.md:249` keeps the old background text, so the change does not reach that override |
| `--own-job` flag on the wait beat | 538 | BUILT | 0.1181.0 3147ee648. `scripts/wait-for-deliverable.sh:239`, "OWN JOB" at `:3132` | rec 0.1189.0 11-20T19:43Z / self 0.1191.0 11-20T21:01Z | none |
| Per-wake idle count re-measured on a complete graph sprint | 538 | NOT BUILT, owed | The counter exists (`docs/analysis/pipeline-efficiency-s317-s322/scripts/idle_wakes_by_role.py`). The entry says no sprint has run the 0.1181.0 release (s323 did not). | n/a | s324 is not closed |
| Prose: serial remediator ends its record with `repair-complete: serial` | 541 | BUILT | 0.794.0. `team-roles/remediator.md:155` | <=0.1174 | none |
| `--complete-repair --dispatch` join and handoff split | 541 | BUILT | 0.796.0 e30737872, 0.815.0 a88f88d45. `scripts/wait-for-deliverable.sh:23`, `steps/_gate-procedures.md:177` | <=0.1174 | none |
| Lease-race trace and atomic lease write | 541 | BUILT | 0.828.0 b503b232e. `hooks/ai-dlc-continue.sh:170` `beat_lease_live` | <=0.1174 | none |
| `live_extend`: a beat does not return on its cap while the agent is live | 541 | BUILT | The entry says batch 257 W9-11; 0.1146.0 925d02f39 lists BL-541, but I did not confirm that is the carrier. `scripts/wait-for-deliverable.sh:2128` header, `:2146` | <=0.1174 | none |
| WARN arms "DISPATCH FINISHED" and a brief WARN; carriers say `--mark-repair` | 541 | BUILT | 0.1273.0 4fd882fa9. `scripts/wait-for-deliverable.sh:1923`, `:2245` | rec 0.1273.0 11-27T05:38Z | none |
| Dispatch guard drops a `mark_file` whose tail contains `<` | 541 | BUILT | 0.1276.0 821023247. `hooks/ai-dlc-dispatch-guard.sh:1842` (anchor not narrowed to the `<` rule) | rec 0.1277.0 11-28T02:52Z | none |
| Shard-close line rendered, no placeholder path | 541 | BUILT | 0.1278.0 2e14947e1. `scripts/render-brief.sh:2` | rec 0.1281.0 11-29T03:38Z | none |
| Producer WARN on a serial path armed without `--complete-repair` | 541 | NOT BUILT (measured, dropped) | The entry records a non-empty false-positive set (batch 268). | n/a | none |
| Open items: guard WARN at dispatch; outcome reading; two serial-named s324 records never sealed | 541 | NOT BUILT, owed | The 0.1273.0 text lists a producer-side brief WARN as owed. | n/a | s324 reading |
| Remediator replays before its own join; `--mark` runs the replay | 804 | BUILT | 0.949.0 94c8dcdc7. `scripts/wait-for-deliverable.sh:702`, `team-roles/remediator.md:125-127`. Pin `rem-serial-replay` at `fixtures/process-rule-pins/run.sh:698` | <=0.1174 | none |
| Join verifier for a stated replay count | 804 | NOT BUILT, decided against | 0.1024.0 417207e69 records it as not built. | n/a | none |
| Re-key the refusal count on both sites | 804 | BUILT (record only) | 0.1246.0 8cc2830da | rec 0.1248.0 11-26T01:31Z / self 0.1250.0 11-26T02:24Z | The outcome reading is owed at s324 close. Of 24 refusals, 0 re-dispatches (entry figure). |
| Parallel serial lanes keyed on files; common-line hit routed to fan-in | 716 | BUILT | 0.913.0 5b5388924. `scripts/join-remediator-shards.sh:981` LANE-COUNT, `:261` FANIN | <=0.1174 | none |
| `ADJUDICATE` deal to parallel read-only adjudicators | 716 | WITHDRAWN | Built 0.1058.0 c70bde5dd, removed 0.1261.0 f7b952d0d. `ADJUDICATE` and `ADJUDICATOR-COUNT` return 0 hits in the join (control LANE-COUNT 3). `scripts/wait-for-deliverable.sh` has 0 "adjudicat" hits. | removal: rec 0.1265.0 11-27T01:43Z | none |
| `PLAN-FILE` / `.join-plan` | 716 | BUILT | 0.1133.0 a03785229. `scripts/join-remediator-shards.sh:988` | <=0.1174 | none |
| `.findings-partition` route file, `CROSS-COUNT`, `CROSS-OPEN` | 716 | BUILT | 0.1173.0 cd008b9a5. `scripts/join-remediator-shards.sh:991`, `:1000`. `steps/_gate-procedures.md:406` | <=0.1174 | none |
| Route-file defects D1, D3 (path-qualified keys, round-one sources) | 716 item 1, 2 | BUILT | 0.1178.0 0727ad849. `scripts/join-remediator-shards.sh:2502` `fp_norm_key` | rec 0.1189.0 / self 0.1191.0 | none |
| One writer per file for an answer fold; section lanes via `--keep-sections` | 716 items 4, 5 | BUILT | 0.1192.0 afc999d21. `scripts/join-remediator-shards.sh:256` | rec 0.1192.0 11-20T22:12Z / self 0.1193.0 11-20T23:07Z | none |
| Remove the "Measured:" narrative from `remediator.md` | 716 item 3 | BUILT | 0.1205.0 03ad3135d. 0 "Measured:" hits (not independently re-derived) | rec 0.1217.0 11-21T20:27Z | none |
| Width-1 tail outcome reading | 716 | NOT BUILT, owed | Needs a graph sprint whose planning runs on 0.1261.0 or later. | n/a | operator has not run one |
| Seal runs the join's own per-part check (`--check-shard`, `--check-part`) | 974 | BUILT | 0.1057.0 598c1ad89. `scripts/wait-for-deliverable.sh:649`, `:700` | <=0.1174 | none |
| Seat dating fix and seat checks in `--check-part` as WARN | 974 | BUILT | 0.1068.0 c7a3afc2f. `scripts/join-remediator-shards.sh:66` `seat_row_check`, `:783` jq-absent | <=0.1174 | none |
| Block-less document-mode shard refused from sealed siblings | 974 | BUILT | 0.1108.0 93cae636f. `scripts/merge-adversarial-shards.sh:947` `cs_sealed` | <=0.1174 | none |
| `part_fields`: advisor, derivations and disposition fields checked at seal | 974 | BUILT | 0.1199.0 511023dc3. `scripts/join-remediator-shards.sh:52` | rec 0.1201.0 11-21T18:52Z / self 0.1202.0 11-21T19:24Z | none |
| Adjudicator batch-name grammar (term 9) | 974 | WITHDRAWN | Built 0.1161.0, removed 0.1261.0. 0 hits for "batch file name" and "adjudicator batch" in `wait-for-deliverable.sh`. | removal: rec 0.1265.0 | none |
| Refusal-resume outcome line, clause 2 | 974 | NOT BUILT, owed | Clause 1 held on s323: 4 resumes against 13. | n/a | needs a sprint on 0.1199.0 or later |
| `DISPATCH FAILED` (failed notice or open request over 1200 s) | 975 | BUILT | 0.1056.0 70818fba5. `scripts/wait-for-deliverable.sh:273`, `:298` | <=0.1174 | none |
| Round-dispatcher covered by `DISPATCH FAILED` | 975 | BUILT | 0.1133.0. `scripts/wait-for-deliverable.sh:1807` | <=0.1174 | none |
| Measuring script `scan.sh` | 975 | BUILT | 0.1146.0 925d02f39 (the entry gives `scan.sh`, no sha). `docs/analysis/dispatch-death-bl975/scan.sh` | <=0.1174 | none |
| Silent-shard report (`REVIEW SEAT HUNG`); `--shard-header` on a repair dir refuses | 975 items 1-3 | BUILT | 0.1192.0. `scripts/wait-for-deliverable.sh:2682` | rec 0.1192.0 / self 0.1193.0 | none |
| Close | 975 | BUILT | LANDED 0.1201.0 (archive line 47485); the bound stays about 21 minutes against the original under 10. | n/a | none |
| Attribute lead time by class (item 1); decide each class (item 2); outcome lines carry lead figures (item 3) | 819 items 1-3 | PARTLY | Extractor classes 0.1026.0 f461fe195. `docs/analysis/pipeline-efficiency-s317-s320/scripts/extract.py:315` idle-wait, `:41` monotone clock. Decisions are analysis only, with no code. Item 3's closing graph sprint is owed. | <=0.1174 | s324 reading |
| Beat poll `--status`; `snapshot-update.sh` one call; edit deny (L1-L3) | 819 | BUILT | 0.947.0 1326b45f5, 0.952.0 abd42574d. `steps/_gate-procedures.md:213`, `:23`, `hooks/ai-dlc-snapshot-edit-deny.sh:5` | <=0.1174 | none |
| Dispatch guard refuses a lead brief with no `Deliverable:` line | 819 | BUILT | 0.1052.0 643447869. `hooks/ai-dlc-dispatch-guard.sh:1848` | <=0.1174 | none |
| Recovery sidecar; `render-brief.sh`; `show-cites.sh`; gate-run runner; escalation validator; resume pre-flight with `route-fresh-start.md`; advisor loaded at start; continue hook allows a stop while a background agent runs | 819 items 4, 5, 7, 8, 9, 10, 11, 13, 14, 15, 17 | BUILT (the first five and the last two items opened) | 0.1194.0 809921d2b. `scripts/render-brief.sh`, `scripts/show-cites.sh`, `scripts/gate-run.sh:2`, `scripts/gate_run.py:371`, `scripts/resume-preflight.sh:2`, `skills/ai-dlc/SKILL.md:452`, `hooks/ai-dlc-continue.sh:2033`, `hooks/ai-dlc-recover.sh:449` sidecar | rec 0.1194.0 11-21T00:58Z / self 0.1195.0 11-21T01:07Z | none |
| Late-step scripts (retro-close runner) | 819 item 8 | MOVED | The entry moves them to BL-1189 (not in my assignment). | n/a | none |
| Item 6 (split `gate-validation.md`) | 819 item 6 | WITHDRAWN | Replaced by item 11. | n/a | none |
| Item 18 (post-compaction advisor call) | 819 item 18 | WITHDRAWN as a change | R is kept; the dispatch hold was strengthened (entry claim). | n/a | none |
| `sub_step` key and Resume sections | 819 item 21 | BUILT | 0.1199.0. `scripts/snapshot-update.sh:85` | rec 0.1201.0 | none |
| Rule bodies 2-12 and 21 moved to `rule-bodies/` behind stubs | 819 item 22 | BUILT | 0.1200.0 34d544aa6. `rule-bodies/rule-2.md` to `rule-12.md` exist. `SKILL.md:119`, I130 at `scripts/validate-enforcement-map.sh:13703` | rec 0.1201.0 11-21T18:52Z | none |
| Step-file half of item 16: recover hook mandates only the Resume row's ranges | 819 item 16 | BUILT | 0.1205.0 03ad3135d. `hooks/ai-dlc-recover.sh:42` `step_ranges` | rec 0.1217.0 / self 0.1220.0 | none |
| Item 19, shrink `SKILL.md` to about 8 KB | 819 item 19 | PARTLY, then WITHDRAWN | 11 bodies moved in 0.1194.0, rules 2-12 and 21 in 0.1200.0; `SKILL.md` reads 39073 B. The operator dropped the rest on 2026-11-21. | rec 0.1201.0 | none |
| Check 12/14/15 trim, gates close through `gate-run.sh`, gates 1 and 2 not converted | 819 | BUILT, with WITHDRAWN part | 0.1243.0 0fd89c8fd; 0.1270.0 786978878. `core/skills/ai-dlc/gates/bug-investigation.arms` exists. Converting gates 1 and 2 is withdrawn, with no catch on record. | rec 0.1271.0 11-27T04:23Z | none |
| Item 23 (a)-(d) wording and the recover-hook gate grammar | 819 | BUILT | 0.1275.0 d880ebf4a. `hooks/ai-dlc-recover.sh:477` | rec 0.1277.0 11-28T02:52Z | none |
| Extension checks as `lead` rows; the outcome reading | 819 | NOT BUILT, owed | `scripts/gate_run.py:371` reads `extension_checks`; the entry says no script id or arm row exists for them. | n/a | the operator will not run a graph sprint until all items are pulled (2026-11-20) |

**(a) Decisions with no work item or code:** not checked. I did not read `docs/analysis/pipeline-efficiency-s323-opportunities-b261.md` sections 8 and 9.

**(b) Built but later than 0.1281.0, or never pulled:**
- Nothing is built after 0.1281.0.
- The last two releases that touch my entries reached graph on 11-28 and 11-29, so s324 (11-20 to 11-29) carried them for little or none of its run:
  - 0.1275.0 (item 23).
  - 0.1278.0 (shard-close line).

**Not read:**
- Backlog 1395-1424, 1441-1491 and 1500-1516 only by key-line extraction.
- BL-538 line 154 onward only to 205.
- `rule-29.md` live_extend text (0 hits, so the carrier is not rule-29).
- The line-level code for items 11, 12, 14, 15 and 20.
- The BL-975 `scan.sh` and `first_action.py` bodies.
- Whether the fixtures named in the entries pass; I ran none.
