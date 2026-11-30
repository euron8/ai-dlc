<!-- reply 2026-11-29T22:28:03.204Z -->

**Summary.**
- Most of the opportunity rows are built. The ones that did not get a built fix are b259 rows 5 and 6 (closed on their own condition or withdrawn), s317-s322 rows 9 and 11 (no backlog item for row 9, no new work for row 11) and s317-s322 row 12 (never filed; deploy-validate appears only in BL-1189).
- All of part (2) is built in ai-dlc. No fix in my set is built after 0.1281.0, apart from a few late edits (see the end).
- Part (3) found two decided changes with no backlog item and no code.

`installed.py` is shorthand "G". For every release at or below 0.1174.0 it prints one line: self-update at 0.1177.0 on 2026-11-20T15:48Z (#1343) and reconcile at 0.1177.0 on 16:17Z (#1344). That is a floor, since those releases were already on graph before s324. Consumer-side precondition is `none` throughout unless I say otherwise. Every release commit was confirmed with the `git log` grep. Each shipping code line was grepped at the tip.

## (1a) s317-s322 opportunity rows 1-13

| # | Entry | Status | Release and code line | G |
|--|--|--|--|--|
| 1 adversary seat | BL-971 | BUILT | 0.1048.0 (edcfbe242), `templates/settings.json.template:9-11` (opus/medium) | G |
| 2 operator questions | BL-972 and BL-841; BL-1175 item 2 | PARTLY. The s323 report says the declare-and-batch half was withdrawn (11 minutes). | See part 2 and the BL-972 row below | G |
| 3 lead bookkeeping | BL-912, BL-913, BL-819 | PARTLY | See part 2 | G |
| 4 serial repair tail | BL-716 | PARTLY | 0.1058.0, 0.1133.0, 0.1173.0, 0.1178.0, 0.1192.0 (route-file defect fixes in 0.1178.0). Latest entry marker 0.1261.0 (ADJUDICATE deal removed). Code is in `join-remediator-shards.sh`; I did not open it. | G |
| 5 join refusal | BL-974 | BUILT | 0.1057.0, 0.1161.0, 0.1199.0 (`join-remediator-shards.sh --check-part`; I did not open it). Entry markers run PARTIAL to 0.1199.0 and I did not see a LANDED line, so call it PARTLY. | G (0.1199.0: reconcile 0.1201.0 11-21T18:52Z #1359, self-update 0.1202.0 19:24Z #1360) |
| 6 dead agent | BL-975 | BUILT | 0.1056.0 (70818fba5), 0.1133.0, 0.1146.0, 0.1192.0; `wait-for-deliverable.sh` DISPATCH FAILED; LANDED 0.1201.0 | G |
| 7 shard dir | BL-976 | BUILT | 0.1055.0 (976538ed9); `core/hooks/ai-dlc-dispatch-guard.sh:1477-1481`; `merge-adversarial-shards.sh:1972` | G |
| 8 gate-1 rework | BL-1166 | BUILT (mechanism) | 0.1168.0 (3976cd8ec); `core/team-roles/dev.md:254`, `steps/implementation.md:241`, `templates/settings.json.template:68`. The item to refuse head-missing, placeholder and empty-section captures shipped in 0.1189.0. The 0.1198.0 and 0.1199.0 carrier items are in place. | G |
| 9 `validate-mutation-red` slowdown | none | NOT BUILT, no entry | Zero hits. Pattern `validate-mutation-red.*(11 s\|slow\|1,010\|4.7)` and `1,010 calls` return 0 in both backlog files. Control in the same run: `sprint-status.yaml` gives 12 open and 36 archive hits. | n/a |
| 10 spawn-ledger | BL-1168 | BUILT. The ledger fix is built; the entry is open until its outcome line. | 0.1168.0 (3976cd8ec); `validate-spawn-ledger.sh:1131` (RECORDS projection), `:747` (`pin_key`) | G |
| 11 git push | BL-1167 | PARTLY | Concurrent consumer pre-push shipped. A tracked-file grep for `PRESUITE_UNITS` and `consumer-presuite-steps` is still owed. The s323 report says the entry has no subject inside implementation. Open items: key 3 steps, decided from graph's first `step elapsed`. | G |
| 12 deploy-validate | BL-1189 items 7-8 (cross-reference) | Not built. The b259 report line 306 says it "did not recur". | none | n/a |
| 13 lead compaction | BL-819 | PARTLY (cross-reference); s323 reads worse | n/a | n/a |

## (1b) b259 opportunity rows 1-12

| # | Entry | Status and evidence |
|--|--|--|
| 1 lead call volume | BL-819, BL-912 | PARTLY. The one-call rule is `steps/_gate-procedures.md:23`, 0.1163.0. |
| 2 batch asks | BL-972 | PARTLY. The batch-at-planning idea is withdrawn (s323 report line 2731). What shipped is 0.1171.0 design choices on recommendation, and 0.1194.0 items 6-9. Open items: close condition and 2. |
| 3 serial adversary and remediator | BL-971, BL-716 | The adversary half is BUILT. The remediator half is PARTLY (see 1a row 4). |
| 4 pre-reviewer | BL-1166 | BUILT. |
| 5 and 6 tiering and small sprint | BL-1171, superseded by BL-1175 item 2 | WITHDRAWN. Closed on its own condition (9a item 6); no code. BL-911 covers the planning-width half only. |
| 7 readiness three times | BL-1169, superseded by BL-1175 item 3 | PARTLY. 0.1169.0 shipped the readiness swap. The saving is about a tenth of the estimate. Not opened by me. |
| 8 trace gate | BL-1170, superseded by BL-1175 item 4 | The planning-time trace run was removed (0.1169.0); I did not open the step text. |
| 9 push | BL-1167 | See above. |
| 10 script costs | BL-1168 | Covers the spawn-ledger fix. `wait-for-deliverable` and `test-pytest-admission` are readings only. |
| 11 BMAD | BL-1173 | BUILT. Part 1 was closed on a reading with no edit. Part 2 shipped in 0.1169.0 as step 7z (reports only). The blocking check shipped in 0.1217.0 (0d0be5471). Code: `core/scripts/validate-bmad-invocations.sh`, `pull.sh:96`, `:1304`, `:1306`, `:1325`. G: reconcile 0.1217.0 11-21T20:27Z #1362; self-update 0.1220.0 11-22T03:00Z #1365. |
| 12 re-take | BL-812 | Records only. |

## (2) s323 report 209-253

Entries are in the Fix column. In every row, 0.1177.0 is the first merge floor; the release itself is already on graph at s324 start. Exceptions are marked.

| Fix | Status | Release, sha and shipping code line |
|--|--|--|
| BL-971 adversary seat | BUILT | 0.1048.0 (edcfbe242); template `:9-11`. `dev-escalated` is opus/medium at `:41-43`. |
| BL-838 dev on sonnet | BUILT | 0.968.0 (909249c28); `:37-39` sonnet/medium. Superseded in part by 0.1048.0. |
| BL-514 sleep poll deny | BUILT | 0.782.0 (6fe903b67); `core/hooks/ai-dlc-foreground-budget.sh`, registered at template `:185`. Still PARTIAL until the next complete sprint reading. |
| BL-976 shard dir | BUILT | See part 1a. |
| BL-1168 spawn-ledger | BUILT | See part 1a. |
| BL-810 one cross agent in carry-over | BUILT | 0.1205.0 closes the entry. `carry-over-evaluation.md:207-208` carries the rule: one cross agent per seat or step. The width fixes are 0.952.0 and 0.1008.0 (`--derived-map` at `merge-adversarial-shards.sh:259`). |
| BL-515 cap-rejected hold | BUILT | 0.784.0 (d48807246); dispatch-guard `CAP RE-SEND` arm at `:144`, `:1070`, `DG_CAP_TEXT` at `:261`. |
| BL-695 party waves | BUILT in part | 0.857.0 (bb6b43902); 0.1088.0 closed it. Waves are prose only (`rule-28.md:175-184`). The detector `audit-party-wave-barrier.sh` was **deleted** in 0.1146.0 (925d02f39): no hit under `core`, `scripts` or `.githooks`, and `git log --diff-filter=D` names it. |
| BL-912 snapshot rule | BUILT | 0.1163.0 (eba0dcd93) plus 0.1221.0 LANDED. Code: `_gate-procedures.md:23`, `core/hooks/ai-dlc-snapshot-edit-deny.sh`, `core/hooks/ai-dlc-inflight-row.sh:254`. |
| BL-911 narrowing and p3 cap | BUILT, with owed items | Both items are code: `merge-adversarial-shards.sh:259` (`--derived-map`) and `_gate-procedures.md:819`, `:849`. The p4-refusal `resolves_divergence` is at `validate-adversarial-convergence.sh:921`. The entry is LANDED in 0.1229.0. |
| BL-507 delta re-review | BUILT | 0.1063.0 (09bec4bc3); `partition-review-diff.sh`, `core/fixtures/carried-findings`. |
| BL-808 evidence excluded from partition | BUILT | 0.1108.0 (93cae636f); `partition-review-diff.sh:18-19`, `:154`, `:322`, `:375` (`--exclude-captures`). |
| BL-809 record-only route | PARTLY | 0.1134.0 (39184970b) shipped items 1 and 2 and part of item 3. `merge-review-shards.sh:510` and `partition-review-diff.sh:469` (route). Open items: item 3's unrefused evidence classes. |
| BL-841 hold-lane prose | PARTLY. LANDED 0.1218.0, claim 2 dropped. | 0.968.0 added four items to SKILL.md. Grepping SKILL.md for `lane`, `held lanes` and `every ready lane` returns 0 now, with `Before any question` as a control (1 hit at `:160`). The surviving wording is `core/skills/ai-dlc/rule-bodies/rule-11.md:207`. |
| BL-550 real paths | BUILT | 0.1135.0 (d619fe62a); `core/scripts/resolve-cited-paths.sh`. 0.1137.0 added the counter. LANDED 0.1254.0. |
| BL-397 evidence sections | PARTLY | 0.1134.0 section-empty arm; 0.1136.0; 0.1199.0 removed QA's REJECT. `validate-handoff-evidence.sh` is the single enforcer. Entry still open. |
| BL-398 early case binding | BUILT | LANDED 0.1218.0. `stories-test-strategy.md:309`, `gate-validation.md:1881`. |
| BL-913 gate transition script | BUILT | 0.1108.0; `core/scripts/gate-transition.sh` (now with BL-1030 `g1_after_g3` and `g2_after_g3`). |
| BL-811 stories cross collapse | BUILT | 0.1071.0 (880d4f87b); `stories-test-strategy.md:634-636`, `:652`. |
| BL-1173 BMAD check | BUILT | See 1b row 11. |
| BL-843 capture-heads render | BUILT | 0.968.0 render; closed 0.1205.0; `validate-handoff-evidence.sh:9`, `:15`. |
| BL-847 QA HARD GATE read | PARTLY | 0.968.0; closed in part in 0.1134.0. `stories-test-strategy.md:572`. Open: `smoke-not-updated` is inert in graph until graph authors `docs/smoke-surface.txt`. |

Cross-references to other clusters:
- BL-1166: 0.1168.0.
- BL-1030: 0.1137.0 (gate 1) and 0.1168.0 (gate 2).
- BL-1167: 0.1168.0 era.
- BL-1175: items 3 and 4 in 0.1169.0.
- BL-716: 0.1173.0 and 0.1178.0.
- BL-972: 0.1171.0.
- BL-975: LANDED 0.1201.0.
- BL-974: PARTIAL to 0.1199.0.
- BL-512 and BL-1005.

## (3) Decided but dropped

The controls were `BL-1175` (5 open hits), `bug-analysis-adversarial` (1 hit in `bug-investigation.md`) and `zzqq9x` (0 hits). Two changes have no backlog item and no code:

| Change | Evidence |
|--|--|
| Fix the two stories-step stalls: `wait-for-deliverable.sh` refuses at the first beat on a permanent header failure, and a silent-shard rule keyed on a `tool_use` with no result. This is section 6.5, line 1151. | BL-1175 item 25 omits the stalls. `silent-shard` appears 0 times in the open backlog and once in the archive. `permanent header` appears nowhere. |
| `bug-investigation`'s fixed adversarial output path overwrites prior files (named a defect). | 0 open hits. The archive hits (4) are unrelated. `bug-investigation.md:122` still writes the fixed path. |

Every other change is carried by an entry:
- BL-1186 items 1-12.
- BL-819 items 11-16, 20, 21 and 22.
- BL-1175 items 23-28.
- BL-1189 items 1-11.
- BL-1190 items 1-5, built in 0.1191.0.
- BL-1191, with `scripts/validate-efficiency-report-coverage.sh` arm PE1.
- BL-972 items 6, 7 and 9.
- BL-1166 item 4, delivered in 0.1189.0.

I checked built status only for BL-1186 items 1-3, 6 and 7 (the admission wall, gates 1 and 2 on one sha, and gate 3 as script arms), BL-1189 items 1-6, BL-1190, BL-1166 item 4 and BL-1191 item 4. I did not check whether BL-1175 items 23-26 or BL-1189 items 9-11 are built.

**The five engine build briefs** (lines 2729 and 2769, held at lead ai-dlc-1d) have no definition in the backlog. Only the report's two lines and three archive lines naming ai-dlc-1d mention them. By inference from the batch 261 cluster E markers they are:
- BL-1186 (E2): the implementation admission wall and gates.
- BL-1189 (E5): sprint review, deploy-validate and retro.
- BL-1190 (E6): the update flow.
- BL-1187 (E7): subagent fixed-context dollars.
- BL-1191 (E8): repeatable efficiency analysis.

## Not read or not done
- I did not open `join-remediator-shards.sh`, the BL-1175 items 23-26, or the BL-1189 retro and deploy items.
- BL-1005, BL-512 and BL-819 were only cross-referenced. The late edits (0.1192.0 to 0.1261.0) are in the entry markers and I did not open their code.
- The sha for each non-bold release is in the loop output. 0.1189.0 and 0.1192.0 did not get their own `installed.py` runs.
