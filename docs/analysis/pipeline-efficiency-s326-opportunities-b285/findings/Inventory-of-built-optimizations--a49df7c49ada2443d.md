<!-- reply 2026-12-12T22:00:08.629Z -->

Of the 61 releases from 0.1282.0 to 0.1342.0, 24 are pipeline-efficiency changes, 30 are consumer correctness fixes and 7 are ai-dlc internal. Of the s324 report's ranked items, 1, 3, 4b, 4e, 4f, 5a to 5c, 6a to 6e and 7a to 7e are built or partly built. 2b, 4a, 5d to 5f, 9b (mostly) and 9c are not. Every backlog entry that carries them is still open except BL-1005. The first release to reach graph after s325 started was 0.1282.0, at 2026-11-30T06:30Z. Nothing from this range was in graph before s325. Releases 0.1338.0 to 0.1342.0 reached graph on 2026-12-11, during s326.

**Wrong labels in the brief**
- The report's "section 5" is titled "Did each earlier optimization work?". The not-built list is its last subsection, "Decided in the s323 report and not built". Section 8 is the ranked plan and section 9 is the decisions.
- The grep in the brief, `--grep='ai-dlc-update reconcile'`, returns 0 commits. The real subjects read `chore(ai-dlc-update): reconcile distribution X → Y`, so I used `--grep='ai-dlc-update): reconcile distribution'`. That returned 55 commits, 52 of them with a version arrow.

## 1. Release classification

I classified by hand from each subject and its CHANGELOG heading and bullets, the way the s324 inventory did. Method: `findings/inventory.md` lines 113-120 classified "by hand from each subject".

| Class | Count | Releases (0.1xxx.0) |
|---|--:|---|
| Pipeline-efficiency | 24 | 1286, 1287*, 1288, 1289, 1290, 1292, 1293, 1294, 1295, 1296, 1298, 1299, 1300, 1301, 1302, 1303, 1304, 1305, 1310, 1311, 1314, 1321, 1325*, 1328* |
| Consumer correctness | 30 | 1282, 1283, 1285, 1291, 1297, 1307, 1308, 1309, 1312, 1313, 1315, 1316, 1317, 1322, 1323, 1324, 1326, 1327, 1329 to 1334, 1337 to 1342 |
| ai-dlc internal | 7 | 1284, 1306, 1318, 1319, 1320, 1335, 1336 |

The counts come from `/private/tmp/claude-501/s/585330788598/scratchpad/inventory.lrgC2G/cnt.py` and add up to 61. The release list is `rel2.txt` in the same directory, produced by `git log origin/main` with a subject regex. Its control: 61 rows for versions 1282 to 1342, so no version is missing.

The starred rows are borderline. Without them the efficiency count is 21. 1287 is a correctness change that carries ranked part 4f, 1325 removes lead polling, and 1328 deletes a check whose recorded fires were all fixed in the record alone. Also borderline are 1308 and 1322, which I counted as correctness, and 1311 and 1321, which I counted as efficiency. 1311 is a mixed release whose efficiency content is the handoff script (6b) and the party-seat brief generator (8a). 1321 is mainly the party-seat guard.

Dates below are commit dates, local -05:00.

| Version | sha | Date | What it changes in the consumer's pipeline | Entry |
|---|---|---|---|---|
| 1286 | 300c83929 | 11-29 | A consumer extension check marked with a `GATE_ARM` line is decided by the consumer's own script. | BL-819 |
| 1287 | 3e11b7b50 | 11-29 | A story with no locked-requirements citation fails the story gate. It used to read SKIP. | BL-819 (4f) |
| 1288 | e716298a3 | 11-29 | Dev, dev-escalated and analyst subagents drop the Skill tool. The capacity probe runs inside the dispatch script. | BL-1187 (9a, 9d) |
| 1289 | c85a82bd8 | 11-30 | The snapshot trims itself to budget at write. The owed-derivations check no longer holds up a resume. | BL-819 (6a, 6d) |
| 1290 | a912b1d1d | 11-30 | Stable strategy ids. A MET pass with an open MAJOR gets a repair record. A decision-form change (8e) is also listed as delivered here. | BL-1175 (8b, 8d, 8e) |
| 1292 | 620b37ee7 | 11-30 | The update flow no longer asks "Merge PR #n?" and driver pulls run no dry-run. | BL-1190 (7a, 7c) |
| 1293 | 584157766 | 11-30 | A held story is printed UNBLOCKED once its predecessors deliver. story-transition syncs both status views. | BL-1186 (1a, 1c) |
| 1294 | 6de1c46ca | 11-30 | The retro commits hook dirt instead of raising a false HARD_BLOCK. The escalation check parses transcripts once. | BL-1189 (5a, 5b) |
| 1295 | e1785cca9 | 11-30 | A hook denies an ask with no `(Recommended)` option and no `UNBADGED:` reason. Route A (proceed on the recommendation) is named where leads read. | BL-972 (2a, 2c, 2d) |
| 1296 | 49bebc760 | 11-30 | Gate 3 decides check 22 waivers and check 5 by script, drops check 19, and names the next gate 3. The dispatch-guard parse is fixed. | BL-1186 (3a, 3b) |
| 1298 | 107cf97bf | 11-30 | Dev's pre-reviewer dispatch drops the role-file line the rendered definition already carries. | BL-1175 and BL-1187 (9b part) |
| 1299 | a850fabfa | 11-30 | SPEC authors and the planning gate run a shape lint. Check 29 grades each bullet by one rule. | BL-819 (4e) |
| 1300 | 3a8b349e7 | 11-30 | The retro no longer waits for commentary. Deploy-validate runs the layer-entry audit before the checkpoint. | BL-1189 (5c) |
| 1301 | 053dd9bdf | 11-30 | The stop hook allows a stop while background work runs. `look.sh` answers state look-ups, and `ctx_*` calls naming it are denied. | BL-819 (6c, 6e) |
| 1302 | 93df15cdc | 11-30 | A gate re-adjudication carries a check's PASS forward when its subject files are unchanged. | BL-819 (4b) |
| 1303 | 404df81a3 | 11-30 | `needs_tip` story edges render their holds. The held-story check reports a missing or undeclared hold. | BL-1186 (1b) |
| 1304 | dc899f6fe | 11-30 | The review merge commits both gates' records and starts gate 3 on that commit. | BL-1186 (3c) |
| 1305 | 5d93dc40f | 11-30 | A refused pull round reuses its detector store. Placeholder fences are decided by script. A second apply is refused by a lock. | BL-1190 (7b, 7d) |
| 1310 | a3da5afc4 | 11-30 | The update skill's SKILL.md is about 16 KB smaller, with rare remedy text loaded on need. | BL-1190 (7e) |
| 1311 | f5e837e2d | 11-30 | Handoff script (6b), party-seat brief generator (8a), round dispatchers removed (8f), the stop-hook queued-notification case, freeze-check and gate-3 auto-start fixes. | BL-819, BL-1175, BL-1186 |
| 1314 | e1f0ebe8d | 12-01 | Repair-round part briefs are generated on every axis, the requirements subject included. | BL-1282 (8a) |
| 1321 | 22decb5a8 | 12-01 | A party repair is refused before its briefs when a seat has no spawn-ledger row. | BL-1175 (8a guard) |
| 1325 | 1124b8b36 | 12-02 | A lead that backgrounds a long Bash call ends its turn and joins on the notification instead of polling. | BL-1295 |
| 1328 | 8d7041246 | 12-02 | QA's gate-1 handoff check no longer requires two of the dev's evidence lines. | BL-1288 |

## 2. The s324 report's lists, item by item

"Built" below is read from the backlog entries' PARTIAL lines and the tree at origin/main 2b7522bff. Every carrying entry is OPEN in `docs/backlog.md`: BL-1186 at line 3068, BL-972 at 2482, BL-819 at 827, BL-1189 at 3330, BL-1175 at 2724, BL-1187 at 3243, BL-1190 at 3390 and BL-1265 at 3498. The exception is BL-1005, which is in `docs/backlog.archive.md`. Each open entry's done condition is an `Outcome measured:` line on a complete sprint.

### The items you named

| Item | Status | Evidence |
|---|---|---|
| Story dispatch when the predecessor's branch exists, by program (1a, 1b, 1c) | **Partly built.** Detection is built. The dispatch itself is still run by the lead. | 1a and 1c are in 0.1293.0 (584157766, 11-30). `validate-held-stories.sh` prints UNBLOCKED with the dispatch and close commands. It runs after every `snapshot-update.sh --activity` call (`core/scripts/snapshot-update.sh:27-28, 980`). 1b is in 0.1303.0 (404df81a3, 11-30). The route, protocol and gate-procedures prose says to run the printed lines (`route.md:98`, `_gate-procedures.md:57-61`). Nothing dispatches by itself. |
| Standing-rulings record | **Not built as a proposal-on-repeat (2b).** The record is unchanged. | No PARTIAL in BL-972 carries 2b. The CHANGELOG for 0.1282.0 to 0.1342.0 has 0 hits for "repeats a decision"; the control, "layer-entry audit", has 4. 0.1341.0 only adds expiry of standing-ruling deferrals. |
| Marked recommendations (2a) | **Built.** | 0.1295.0 (e1785cca9, 11-30). `core/hooks/ai-dlc-ask-shape.sh` denies an ask with no badge. Replayed on s323 and s324, 59 of 107 asks would be denied. The `path:line` premise check is advisory only, because 32 of 103 historical refusals were false positives. BL-972 is OPEN; the outcome reading is owed on the next complete sprint. |
| Proceed-on-recommendation (2c) | **Built as a reading plus a prose fix.** | Same release. Route A sat only in `rule-11.md` and was left out of SKILL.md at 0.1200.0; there were 0 lead Reads of `rule-11.md` in the s324 window. SKILL.md Rule 11(a) now names it. |
| A refusal the lead cannot clear stops only its own lane (2d) | **Built as one prose sentence** in `_gate-procedures.md`. | Same release. |
| Final story gate as a program (3a, 3b, 3c) | **Partly built.** The lead still dispatches the adjudicator. | 3a and 3b are in 0.1296.0 (49bebc760, 11-30): checks 5 and 22 by script, standing waiver, check 19 dropped. 3c is in 0.1304.0 (dc899f6fe, 11-30): the program starts gate 3 on the records commit. The later fixes are 0.1311.0 (freeze-check) and 0.1319.0. |
| Step-closing gates adjudicating judgment checks only (4a) | **Not built.** | `core/skills/ai-dlc/gates/planning.arms` still has `judgment` rows for 1, 2, 3, 4, 7, 16, 1c, 20, 27, 29. The same list appears in the s324 report. Since 0.1282.0 only a `29a` row was added to that file. BL-819 item 11 carries it. |
| Re-adjudicate only what failed (4b) | **Built, opt-in.** | 0.1302.0 (93df15cdc, 11-30). Core ships no default `read_roots`. Graph added `gate-read-roots.json` in commit 1d02eab76 (11-30 08:13 -05:00). |
| Late steps beside the operator's production decisions (5c) | **Partly built, by design.** | 0.1300.0 (3a8b349e7, 11-30) removes the retro's pause for commentary and runs the layer-entry audit before the checkpoint. The BL-1189 design (Q3-5c) kept the retro document, the party and the live deferral re-checks after the last disposition, because the decision window changes the logs they read. Decision rule applied by the lead: the overlap that saves nothing more than about 6 minutes was not adopted. |
| Role-file-in-prompt token cost (9b) | **Partly built.** | 0.1298.0 (107cf97bf, 11-30) strips one of four classes: 22 Reads, $0.15 a sprint at s324 volume. 0.1276.0 (2026-11-27) and 0.1278.0 (2026-11-28) are earlier steps. The remaining prompt-rewrite strip (80 spawns, about $4.5 a sprint) is recorded "Not built" in BL-1187: it does not pay for a prompt-rewriting guard. Item 1's measurement is owed to s325. |
| Skills list on nine roles (9a) | **Partly built: 3 roles of 9.** | 0.1288.0 (e716298a3) disallows Skill for dev, dev-escalated and analyst. The six that executed Skill at least once keep it: adversary, architect, pm, pm-escalated, remediator, tea. The Skill-only effect is not measured in the entry. |

### The rest of section 5, "decided and not built"

| Item | Status |
|---|---|
| Gate-3 checks 19, 5, 22 as scripts | Built in 0.1296.0 (checks 5 and 22 by script, check 19 dropped by operator ruling). |
| One adjudicator for judgment checks only | Not built (4a above). |
| Validators run as the producing step's last action | Not found in any CHANGELOG entry for 0.1282.0 to 0.1342.0. The one hit for "last action" is an unrelated SPEC author sentence. |
| `gate_types` per consumer extension check | Not separately recorded. `GATE_TYPES` and `GATE_ARM` lines exist (0.1286.0, 0.1297.0, 0.1308.0); graph's own checks gain nothing until graph adds native wrappers. |
| Consumer extension checks as rows the gate program decides | Built in 0.1286.0, with fixes in 0.1297.0 and 0.1308.0. |
| Shell-read look-up and stop-hook forced continuations | Built: 0.1301.0, 0.1311.0 (queued-notification case), 0.1325.0 (background Bash join). Graph effect not read. |
| Step files reduced to their judgments (9c) | Not built, and they grew. Bytes at 0.1282.0 then now: deploy-validate 51,690 to 64,840; implementation 56,858 to 61,049; carry-over 22,309 to 23,730; sprint-review unchanged at 12,988. |
| Dev's handoff check as an enforced last action | Not built. `validate-handoff-evidence.sh` is still prose in `core/team-roles/dev.md:288-309`. |
| `bug-investigation.md` fixed adversarial path | Still present at `core/skills/ai-dlc/steps/bug-investigation.md:122`. The CHANGELOG has 0 hits for `bug-analysis-adversarial`. |
| `validate-locked-anchor.sh` "EXAMINED NOTHING" | Built in 0.1287.0 (3e11b7b50). |
| Sprint-review pre-staging rule move | Not found in any release; no record located. |

### Section 8 parts not already settled, and section 9

| Part | Status |
|---|---|
| 4c, extension rows with no scope recorded by the program | Not separately recorded; 0.1286.0 and later cover who decides a row, not the scope record. |
| 4d, reading of the consults after the gate hook's denials | A reading was filed with no hook change (every deny arm kept). |
| 4e, Check 29 lint at SPEC authoring | Built in 0.1299.0. |
| 4f, locked-anchor empty pass | Built in 0.1287.0. |
| 5a, `retro-open.sh` guards | Built in 0.1294.0, with a recorded finding in 0.1308.0 that one clause was unfounded. |
| 5b, escalation check reports all at once and runs fast | Built in 0.1294.0 (one `--cite-batch` call). |
| 5d, deploy read-only checks in one block | Not built. The only trace is that the layer audit runs beside the read-only sections in 0.1300.0. |
| 5e, decision shape check | Not built. |
| 5f, consumer extension's required steps printed at entry | Not built. |
| 6a to 6e, the lead's own time | 6a and 6d in 0.1289.0. 6c in 0.1301.0. 6e in 0.1301.0 and 0.1311.0. 6b, the handoff script, is in 0.1311.0 and partly built: later fixes in 0.1312.0, 0.1321.0, 0.1332.0. |
| 7a to 7e, the update flow | 7a and 7c in 0.1292.0. 7b and 7d in 0.1305.0. 7e in 0.1310.0, marked "partial". |
| 8a to 8f, stories and the planning cycle | 8b, 8d and 8e in 0.1290.0. 8c closed on a reading in 0.1298.0. 8a and 8f in 0.1311.0, with 8a continued in 0.1314.0, 0.1321.0 and 0.1337.0. |
| 9d, the vacuous capacity check | 0.1288.0 moved the probe into the dispatch script. I did not verify that the old check is gone. |
| 10, the measuring instrument | BL-1265 is still OPEN in `docs/backlog.md`. ai-dlc-32 owns its reading. |
| 9a items 1 to 5, operator decisions | Pull pace and push notification stayed as ruled. The probe stays unset. No release is needed. |
| 9b, kept or not built | A one-hour subagent cache was not built, by decision. The dispatcher removal (8f) landed in 0.1311.0. |

## 3. When each reached graph

Source: `git -C /Users/n8/git/graph log --all --grep='ai-dlc-update): reconcile distribution'` for 2026-11-27 to 2026-12-13. It returned 55 commits, 52 with an `X → Y` subject, and `map.py` takes each release's first reconcile commit at or above its version. The script and output are `map.py` and `map.out` in `/private/tmp/claude-501/s/585330788598/scratchpad/inventory.lrgC2G/`.

The phase uses the fixed edges: s325 starts 2026-11-29T22:01Z, s326 starts 2026-12-08T00:28Z. The reconcile branch commit comes after the self-update commit by minutes to about 90, and the reconcile PR merge comes some minutes after the branch commit. The date is the branch commit, which is the earliest the engine is live.

| First reconcile branch commit, UTC | Graph sha | Carries releases | Phase |
|---|---|---|---|
| 11-28 02:39 | 37e954f63 | up to 0.1277.0 | before s325 |
| 11-29 03:08 (PR merge 03:38) | 8b460f431 | up to 0.1281.0 | before s325; every release before 0.1282.0 |
| 11-30 06:30 | 3ffe47ab7 | 1282 | s325 |
| 11-30 07:37 | 9792f61c9 | 1283 to 1290, so 1286, 1287, 1288, 1289, 1290 | s325 |
| 11-30 11:47 | 6f9052341 | 1291, 1292 | s325 |
| 11-30 12:32 | d9347b575 | 1293 to 1305, so 1293 to 1296, 1298 to 1305 | s325 |
| 11-30 13:32 | e1cf1c09b | 1306 | s325 |
| 11-30 23:07 | b9d81e499 | 1307 | s325 |
| 12-01 01:05 | de32bd9d7 | 1308 to 1311, so 1310, 1311 | s325 |
| 12-01 11:04 to 12:22 | a571640dd, 4dcc1f8b1, e9105d35d | 1312, 1313, 1314, 1315 | s325 |
| 12-01 18:55 | 4225f4407 | 1316 to 1321, so 1321 | s325 |
| 12-02 08:05 | 78154edcb | 1322, 1323 | s325 |
| 12-02 10:16 | 9b26d0221 | 1324 | s325 |
| 12-03 01:38 | 1fb13d557 | 1325 | s325 |
| 12-03 07:56 | 72841a36b | 1326, 1327 | s325 |
| 12-03 08:53 | 02be95ea5 | 1328 | s325 |
| 12-04 18:56 and 19:35 | 6bf936fe8, ad3edd031 | 1329, 1330 | s325 |
| 12-05 15:44 and 16:03 | 21f472aff, c05527f10 | 1331, 1332 | s325 |
| 12-06 08:15 | 89af37276 | 1333 to 1337 | s325 |
| 12-11 23:49 (PR merge only) | f0b884522 | 1338 to 1342 | s326 |

Every efficiency release in section 1 reached graph during s325: the first of them, 1286, 1287, 1288, 1289 and 1290, 9 h 36 min after s325 started (07:37Z against 22:01Z). None reached graph before s325. None first reached graph during s326, because the 0.1337.0 to 0.1342.0 reconcile carries only classes C and I plus the 0.1337.0 repair.

The last s325 reconcile was 12-06 08:15Z; nothing was pulled between then and 12-11 23:49Z, which is why 1338 to 1342 are an s326 pull. The s325 sprint branch also landed on main on 12-06 (graph commits ac7cc6975 and 0e05f6a00, 19:17 to 19:50 -05:00).

## Not measured, and whether it was available

- Graph's effect of each built item (wall clock, cost). This is BL-538, 716, 819, 972, 1175, 1186, 1187, 1189, 1190 and 1265 of ai-dlc-32's READINGS list. Available on the shared extraction. Not taken, by instruction.
- Whether graph added the consumer-side hooks that make 0.1286.0 (extension scripts) and 0.1302.0 (`gate-read-roots.json`) act. I saw only graph commit 1d02eab76. The extension scripts' presence in graph was available (read-only) and not read.
- The classification of the starred and mixed releases is by hand from subject and CHANGELOG bullets, not from the diffs. A diff read was available.
- 0.1288.0's removal of the vacuous capacity check, and the status of 4c, 5d to 5f and the pre-staging rule move, rest on absence greps. Each had a same-run control with non-zero hits, but a BL entry I did not read could carry them under other wording. The backlog files were available to read in full.
