<!-- reply 2026-11-29T22:25:30.693Z -->

Summary: the items from all seven entries that the engine can ship are built in ai-dlc at 0.1281.0. The two real gaps are that graph has not set the admission probe that items 1–3 need, and that none of the entries has an `Outcome measured:` line. Three BL-1186 sub-items were deliberately left as judgment, and BL-1212 item 3 is open upstream. Nothing in these entries ships after 0.1281.0.

Legend:
- **SU** is the first graph self-update merge (engine scripts).
- **RC** is the first graph reconcile merge (rulebook prose).
- Times are UTC, from `installed.py`.
- Every release has exactly one commit and one CHANGELOG heading at the tip.
- Every BUILT row's code was opened at the tip.

**BL-1186 (open; PARTIAL records at 0.1189.0, 0.1199.0, 0.1270.0, 0.1276.0, 0.1280.0, 0.1281.0)**

| Change | Item | Status | Release, sha, code | First on graph | Precondition |
|---|---|---|---|---|---|
| Capacity check before wave 1 | 1 | BUILT | 0.1189.0 08d9c6b3d; `core/skills/ai-dlc/steps/implementation.md:130` | RC 11-20 19:43 #1345; SU@0.1191.0 11-20 21:01 #1348 | Needs `AI_DLC_SUITE_ADMISSION_PROBE`. Graph's `.claude/settings.json` reads 0 for it (control `"env"` reads 1). With no probe the suite runs directly. |
| Single-flight suite queue in place of polling `wait-for-deliverable.sh` | 2 | BUILT | 0.1189.0; `core/scripts/suite-admission.sh:13,19-20,35` (QUEUED exit 75); called from `dev.md:156`, `qa.md:33` | as item 1 | Same probe. |
| Escalate after a bounded number of refusals | 3 | BUILT | 0.1189.0; `suite-admission.sh:20,97,114` (exit 76, one HARD_BLOCK entry, needs `--sprint`) | as item 1 | Same probe. |
| Shared-source stories run together; wave plan by content dependency | 4 | BUILT | 0.1189.0; `_dispatch-protocol.md:36,220,230` | RC #1345 | none |
| Held or operator-labelled item carries a resolvable source | 5 | PARTLY | 0.1199.0 511023dc3; `core/scripts/label-source-check.sh`, `carry-over-evaluation.md:138`, `implementation.md:747` | RC 11-21 18:52 #1359; SU@0.1202.0 11-21 19:24 #1360 | Not built: labels outside Status lines and the snapshot, and the standing-rulings lookup. |
| Gates 1 and 2 on one frozen sha, one merged rework | 6 | BUILT | 0.1189.0; `implementation.md:503,516,529` | RC #1345 | none |
| Gate 3: check 16 and the new check 2c as scripts | 7 | BUILT | 0.1189.0; `enforcement-map.yaml:165,238,285`; `implementation-g3.arms:14,29` | SU #1348 | none |
| Gate 3 runs through `gate-run.sh arms`; check 4 becomes a script | 7a | BUILT | 0.1199.0; `gates/implementation-g3.arms:16` | SU #1360 | none |
| Checks 8 and 10 flipped to script | 7 | WITHDRAWN | Operator ruling, 0.1199.0; `implementation-g3.arms:20,22` are `judgment` | n/a | none |
| Check 3 flipped to script | 7 | WITHDRAWN | Operator ruling, 0.1280.0; `implementation-g3.arms:15` is `judgment` | n/a | none |
| Check 7 as a script | 7 | BUILT | 0.1280.0 3cd05bf88; `validate-gate3-tables.sh:200`, `implementation-g3.arms:19` | RC 11-29 03:38 #1395 | Arm unmeasured on uncommitted lead state. |
| Check 7 fix-forward (lead record or deferred deliverable no longer FAILs) | 7 | BUILT | 0.1281.0 3adf6453e; `validate-gate3-tables.sh:200-202,229,295` | RC #1395 | Graph pulls to 0.1280.0 would hit 7 false FAILs before this fix. |
| Check 19m (Self-Discrimination Map) as a script | 7 | BUILT | 0.1280.0; `validate-gate3-tables.sh:2-12`, `implementation-g3.arms:31` | RC #1395 | none |
| Check 19 and check 5 as scripts | 7 | NOT BUILT | `implementation-g3.arms` rows 19 and 5 are `judgment` (control: 16 is `script`) | n/a | none |
| Gate-3 script rows for 22 | 7 | NOT BUILT | `implementation-g3.arms:32` is `judgment` | n/a | none |
| `.arms` files for implementation gates 1 and 2 | (7) | WITHDRAWN | 0.1270.0 786978878; `ls gates/` shows no `implementation-g1`/`g2` | n/a | none |
| Bug-investigation gate closes through `gate-run.sh` | (7) | BUILT | 0.1270.0; `gates/bug-investigation.arms` | RC 11-27 04:23 #1392 | none |
| `dispatch-story.sh` | 8 | BUILT | 0.1189.0; `core/scripts/dispatch-story.sh:16` | SU #1348 | none |
| Dev runs the handoff check as its last action | 9 | BUILT | 0.1189.0; `core/team-roles/dev.md:350` | RC #1345 | none |
| Commit run summaries, not logs | 10 | BUILT | 0.1189.0; `dev.md:341` | RC #1345 | none |
| `story-transition.sh` | 11 | BUILT | 0.1189.0; `core/scripts/story-transition.sh:2` | SU #1348 | none |
| Cut dead task-list and self-validate sections | 12 | BUILT | 0.1189.0; both tokens read 0 in `implementation.md` (control: `auth` reads 8) | RC #1345 | none |
| Records-only reworks refused at handoff | 13 | PARTLY | 0.1189.0; `validate-handoff-evidence.sh:276,668,676` | SU #1348 | Strict only when the story's base validator carries `# HE_STRICT_TIER: 1`. |
| Re-armed gate 3 keeps the earlier plan as `.plan.<N>` | 14 | BUILT | 0.1276.0 821023247; `gate-transition.sh:62,135,334-336` | RC 11-28 02:52 #1394 | none |

- **Still owed from BL-1186's own text:** the `Outcome measured:` line (the entry says s325 at the earliest), item 5's residual, and check 3 and check 19, which stay with the adjudicator.
- **Dollar claims:** the PARTIAL lines claim the adjudicator seat falls from about $65.7 to about $13. I did not re-derive that.

**BL-1005 (open; PARTIAL records at 0.1272.0 and 0.1276.0)**

| Change | Status | Release, code | First on graph | Precondition |
|---|---|---|---|---|
| Stories `--derived-map` prints the full map (`full width:`); the merge still stamps `shard_set_derived_from` | BUILT | 0.1272.0 ef99eb33d; `core/scripts/merge-adversarial-shards.sh:223,588,3064` | RC 11-27 05:38 #1393 | none |
| Prose and appendix say a stories shard reviews the whole story | BUILT | 0.1272.0; `adversary-later-pass.md:26`, `_gate-procedures.md:770,798` | RC #1393 | none |
| Part briefs carry the `artifact_sha` pair rule | BUILT | 0.1276.0; `gen-round-briefs.sh:170` | RC #1394 | none |
| `adversarial-shard-merge` fixture arms DVa, DVb, DVc | BUILT | 0.1276.0; `core/fixtures/adversarial-shard-merge/run.sh` (3 hits) | n/a | none |
| Narrowing for document and subject modes | Kept by design | n/a | n/a | none |

- Still owed: the `Outcome measured:` line on s325. The p3 decision (keep full width) is recorded in the entry's own text.
- Graph's s324 p3 ran before this fix reached it.

**BL-1212 (open; PARTIAL records at 0.1229.0, 0.1233.0, 0.1241.0, 0.1243.0, 0.1257.0, 0.1260.0, 0.1278.0)**

| Change | Item | Status | Release, code | First on graph |
|---|---|---|---|---|
| Bound the four instruction sites | 1 | BUILT | 0.1229.0 8ef9b6eb4; `gen-round-briefs.sh:113,114`, `render-agent-definitions.sh:254`, `ai-dlc-continue.sh:2142,2151` | SU 11-25 12:23 #1374 |
| Check 2 reads open escalations through `--open` | 2 | BUILT | 0.1233.0; `gate-validation.md:312` (old whole-Read bullet reads 0), `validate-escalation-status-vocabulary.sh:46-72` | SU #1374 |
| Read-intent continuation guard | 3 | BUILT | 0.1241.0; `ai-dlc-recover-gate.sh:260-268`, `ai-dlc-handoff-entry.sh:122-181` | RC 11-25 14:03 #1375; SU 11-25 22:06 #1376 |
| The denial itself (context-mode allowlist or size setting) | 3 | NOT BUILT | Upstream, outside this repo | n/a |
| Digest and SKILL.md Reads in bounded chunks | 4 | BUILT | 0.1257.0 and 0.1260.0; `ai-dlc-recover.sh:381,391`, `SKILL.md:30,52,87` | RC 11-26 15:29 #1387; SU 11-27 00:48 #1389 |
| Hint limit capped at 16384 bytes | 5 | BUILT | 0.1241.0; `ai-dlc-handoff-entry.sh:181` | SU #1376 |
| `rule-23.md` names `ai-dlc-protected-set.sh` | 6 | BUILT | 0.1243.0; `rule-23.md:48` | RC 11-26 00:28 #1378 |
| `pre-ai-dlc` exclusion judged on the raw path | 7 | BUILT | 0.1243.0; `ai-dlc-protected-set.sh:16,109` | SU 11-26 02:24 #1381 |
| Remaining whole-Read sites (26 converted) | 4 | BUILT | 0.1278.0 2e14947e1 | RC 11-29 03:38 #1395 |

- **Control for the 0.1278.0 row:** a rescan of `core/skills/ai-dlc/steps`, `core/team-roles`, `gen-round-briefs.sh` and `core/hooks` for "Read … whole/in full" without offset/chunk wording leaves only the intentional leftovers. These are `gate-validation.md:830,842`, the gate-closing reads in `ai-dlc-recover.sh:390` and `ai-dlc-recover-gate.sh:6`, and comments.
- **Consumer side:** 0.1278.0 has no self-update merge on record, only the reconcile.
- **Still owed:** item 3's upstream half, and the done condition (every denial instruction bounded, remaining class closed upstream or by a slice).

**BL-846 (PARTIAL, 0.968.0 909249c28; already on graph at s324 start)**

| Change | Status | Code |
|---|---|---|
| QA class sweep (`## Class Sweep (HARD GATE)`, `Instances:` line) | BUILT | `core/team-roles/qa.md:432-438,467`; `appendix/qa-shard.md:29` |
| Dev rework brief carries each `Instances:` list | BUILT | `implementation.md:273` |
| Fixture arm seeding two instances | WITHDRAWN | Pins replace it, per the entry. |

- Owed: the `Outcome measured:` line. A line is already filed, but its verdict says the step did not fall. The entry still wants a sprint with enough same-class pairs.

**BL-397 (PARTIAL; verdict "did not fall")**

| Change | Status | Release, code |
|---|---|---|
| Pre-Flight scaffold (c): four evidence headings | BUILT | 0.674.0 f7eec6f58; `stories-test-strategy.md:326,331,336,346` |
| Dev `## QA Handoff Evidence` | BUILT | `dev.md:265,271` |
| QA Handoff Evidence Precondition REJECT | WITHDRAWN | Removed in 0.1199.0; token reads 0 in `qa.md`, `qa-shard.md` and `implementation.md` |
| Code-review baseline-fixture sweep | BUILT, relocated | `appendix/code-reviewer-api-fields.md:19`; reads 0 in `code-reviewer.md` |
| Arm (r) SECTION-EMPTY, a WARN | BUILT | 0.1134.0 39184970b; `validate-handoff-evidence.sh:566,2061` |
| `full-collection-filtered` refusal and `run-filter` (BL-1016) | BUILT | 0.1129.0 70ef6ee87; `validate-handoff-evidence.sh:499,1301`, `record-only-diff.sh:11` |
| Recorded-working-directory arm | BUILT | 0.1136.0 27fded102; `validate-handoff-evidence.sh:512` |
| Fixture `story-evidence-scaffold` | BUILT | Six `story-evidence-scaffold*` fixture directories exist. |

- All of this predates s324 and was on graph already.
- The one open claim is value evidence, which only a consumer sprint can supply.

**BL-508 (PARTIAL; verdict "did not fall")**

| Change | Status | Release, code | First on graph |
|---|---|---|---|
| `siblings:` field, fences, serial remediator on every repaired edit | BUILT then REMOVED | Built in 0.786.0 4aa734c4c; removed in 0.1246.0 8cc2830da. `SERIAL-REQUIRED` reads 0 in `join-remediator-shards.sh` (control `ESCALATED-COUNT` reads 9). `siblings` survives only in the entry's self-probe at lines 1385-1411. | RC 11-26 01:31 #1379; SU 11-26 02:24 #1381 |
| New dispatch rule (ESCALATED, CROSS, WORKLIST counts) | BUILT | 0.1246.0; `_gate-procedures.md:1160` | RC #1379 |
| Crashed worklist still routes a serial round (`WORKLIST UNASSESSED`) | BUILT | 0.1254.0 d34c500d1; `join-remediator-shards.sh:967,2684,2742` (the entry cites `:2753`, so the lines moved) | RC 11-26 14:14 #1384; SU 11-26 14:29 #1385 |

- Owed: the `Outcome measured:` line.

**BL-512 (PARTIAL)**

| Change | Status | Release, code |
|---|---|---|
| Dispatch guard refuses a gate-adjudicator dispatch over a bad Check 22 waiver | BUILT | 0.784.0 d48807246; `core/hooks/ai-dlc-dispatch-guard.sh:156-162` |
| Everything newer than 0.784.0 | Records only | No code. |

- Already on graph at s324 start.
- The guard's own arm fired 0 times in s323, per the entry.
- The 0.1276.0 record keeps the gate-adjudicator pass of these gates.
- Owed: the `Outcome measured:` line.

**(a) Decisions in section 8 or 9a/9b with no work item or code**
- **Gate-3 scripts for checks 22 and 5:** section 9b says "script arms (22, 16, 5 …)". Only 16 and 2c shipped. Checks 22 and 5 stay judgment (the entry says each keeps a judgment half), and no backlog item records that as a drop.
- **Rule table for 19, 10, 8, 4, 7, 3 "after proof":** done for 4 and 7, and 19m was added. 8 and 10 are withdrawn by ruling, 3 stays judgment by ruling, and 19 itself stays judgment.
- **Decision 9a-5 (BL-1166 item 3 withdrawn):** the replacement is carried by BL-1186 item 13 (`validate-handoff-evidence.sh:668`).
- **Row 4 "records-only classes refused at handoff":** only a WARN unless the story base carries the `HE_STRICT_TIER` marker.

**(b) Built but not on graph, or after 0.1281.0**
- Nothing in these entries is after 0.1281.0.
- Releases 0.1270.0 and later show only a reconcile merge in `installed.py`, with no self-update at or above the target. The script half of 0.1270.0 through 0.1280.0 may rely on the reconcile pull. I did not establish that.

**Not read**
- BL-1186 and BL-1005 provenance and measurement paragraphs, beyond the item lists and PARTIAL lines.
- Earlier sections of the analysis doc.
- Fixture bodies, apart from grep counts.
- Graph's own `scripts/pytest_admission.py` behaviour.
- BL-846, BL-397 and BL-508 outcome figures; I did not re-derive them, per the brief.

**Files**
- Scratch scripts and outputs are in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-bl/`.
