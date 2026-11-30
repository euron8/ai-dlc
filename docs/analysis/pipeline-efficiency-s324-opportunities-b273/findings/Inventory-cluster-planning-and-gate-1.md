<!-- reply 2026-11-29T22:25:22.461Z -->

**Summary**
- BL-1175, BL-1166, BL-1030, BL-1167 and BL-1168 each have BUILT parts, and none is closed. Every one waits on an outcome reading from a complete graph sprint on the new engine.
- BL-1175 is the largest, with items 0–28. Items 1, 2 and 28 were never built, by decision. Item 3 was swapped rather than removed. Item 3 of BL-1166 was withdrawn.
- Nothing in these five entries needs a consumer setting or extension. Graph's own `scripts/pytest_admission.py` is only BL-1186's concern, not these entries'.

I verified at the 0.1281.0 tip by grep and by opening code. I ran no fixtures.

Release shas below: 0.1137.0 d24ba3347; 0.1168.0 3976cd8ec; 0.1169.0 50b367a24; 0.1170.0 6b00db863; 0.1174.0 dd7f349e7; 0.1178.0 0727ad849; 0.1181.0 3147ee648; 0.1189.0 08d9c6b3d; 0.1192.0 afc999d21; 0.1198.0 73200bcd7; 0.1199.0 511023dc3; 0.1216.0 424f478ac; 0.1219.0 d097c9834; 0.1229.0 8ef9b6eb4; 0.1246.0 8cc2830da; 0.1260.0 b805214c5; 0.1263.0 cbe6abee6; 0.1266.0 461d79d09; 0.1279.0 9fbf82219. Each has a matching CHANGELOG heading.

"Graph first" below is the `installed.py` output as (self-update, reconcile), UTC.

| Change | Item | Status | Release, code | Graph first | Not met |
|---|---|---|---|---|---|
| **BL-1175 (planning)** | | | | | |
| Class table and cost-scaling reading, no code | 0 | BUILT (reading) | 0.1169.0 | n/a | none |
| Tier per story, not per sprint | 1 | NOT BUILT, closed on reading. The sprint-wide tier still reads `≥3 stories touching service code paths` at `core/skills/ai-dlc/rule-bodies/rule-8.md:15` and `steps/route-fresh-start.md:273`. | none | n/a | none |
| Lighter per-story party and elicitation rounds for untagged stories | 2 | NOT BUILT, closed on its own condition (operator 2026-11-20) | none | n/a | none |
| One readiness run, and no unread file | 3 | PARTLY. The readiness run is kept under `intent=readiness` (`stories-test-strategy.md:33,587`; `bug-investigation.md:258`). The `intent=sprint-planning` call is gone (0 hits, control above). The "run §3 only if §1 failed" half was not built. Measured saving 0 h. | 0.1169.0 | (0.1177.0, 11-20 15:48; 0.1177.0, 11-20 16:17) | none |
| Planning-time trace run removed | 4 | BUILT as a removal. `stories-test-strategy.md` has 0 `bmad-testarch-trace`. `gate-validation.md:2955` and `:3031` say no `--trace-verdict` is passed. No replacement check was added. | 0.1169.0 | same | none |
| Pass 2 no wider than the pass-1 repair | 5 | NOT BUILT. Closed on reading (BL-911 owns the mechanism). | none | n/a | none |
| Repair-introduced MAJORs stop blocking, via a quote join | 6 | BUILT. Merge snapshots at `merge-adversarial-shards.sh:1471,1511`. Arm R at `validate-adversarial-convergence.sh:414`. Mandatory `quote:` at `adversary.md:105`. | 0.1174.0 | (0.1177.0, 11-20 15:48; 0.1177.0, 11-20 16:17) | none |
| Repaired-exit fixture twin | 7 | BUILT. `receipt-bl814.sh:141`. | 0.1181.0 | (0.1191.0, 11-20 21:01; 0.1189.0, 11-20 19:43) | none |
| Story added between passes no longer trips the 25% ceiling; rename pairing | 8 | BUILT. Merge pairing at 20% shared bytes; false-positive shape named in the entry. | 0.1199.0, 0.1216.0 | (0.1202.0, 11-21 19:24; 0.1201.0, 11-21 18:52) | none |
| J3 stamp-era binding, first-pass NOTE, multibyte quote join | 9, 14, 10 | CLOSED on reading. Item 14's first-pass guard is held by fixture arm RI9 (0.1216.0). | 0.1199.0, 0.1216.0 | same | none |
| Arm R readable off the merging checkout | 11 | BUILT. `content-seal.sh --program-row` (`:103`), called at `validate-adversarial-convergence.sh:798`. | 0.1181.0 | (0.1191.0; 0.1189.0) | none |
| `--rerun` refusal message | 12 | BUILT as a message change only. `out_matches` at `merge-adversarial-shards.sh:3077`. | 0.1181.0 | same | none |
| Pass-file header counts disbelieved if the bytes moved | 13 | BUILT in five parts: body counts at `:1981`/`:810`; era-open sibling reads (0.1199.0); history-recovered counts (0.1216.0); SKIP-path residual closed (0.1199.0). | 0.1181.0–0.1216.0 | (0.1191.0; 0.1189.0) | none |
| Merge starts per series | 15 | PARTLY. `--batch` at `:1995` and `ac_inproc` at `validate-adversarial-convergence.sh:743`. Merge starts in fixture shard c fell from 22 to 0 (decl), under the original baseline of 8. The entry still calls it owed. | 0.1216.0, 0.1266.0, 0.1279.0 | 0.1279.0: (no self-update row; 0.1281.0, 11-29 03:38) | none |
| Fixture-time cost reading (no change shipped) | 16 | CLOSED on reading | 0.1185.0 | n/a | none |
| `stories:` sentence moved ahead of the gate; bug path; Check 5 remedy | 17 | BUILT. `stories-test-strategy.md:576`, `bug-investigation.md:264`. | 0.1181.0 | (0.1191.0; 0.1189.0) | none |
| Residual trace prose fixed | 18 | BUILT. `gate-validation.md:3031`. | 0.1181.0 | same | none |
| Story `frs:` joined to the PRD | 19 | BUILT. `validate-spec-join.sh:1078`, key at `:150`. | 0.1181.0 | same | none |
| Late architecture-decision route stated | 20 | BUILT. `_gate-procedures.md:1025`, `bug-investigation.md:226`. | 0.1181.0 | same | none |
| Test-strategy split check reads the real story column | 21 | BUILT. `validate-adversarial-convergence.sh:4152,4170`. Follow-on in 0.1216.0 (fixture world hsplit). | 0.1199.0, 0.1216.0 | (0.1202.0; 0.1201.0) | none |
| Fence and record mechanics by script | 22 | BUILT. `architecture-close.sh`, `requirements-bookkeeping.sh`. | 0.1192.0 | (0.1193.0, 11-20 23:07; 0.1192.0, 11-20 22:12) | none |
| Requirements reshaped | 23 | PARTLY. Scripted: `--precheck` with QUOTE and ATTRIB classes (`requirements-bookkeeping.sh:11-13`), quote-locator pre-check, `--rederive`. Closed on reading: the `source:` pre-check and unquoted attributions (item (h)). Not shown by program: brief and impact-doc out of the reviewed subject, SPEC rendered once, NFR shard split. | 0.1192.0, 0.1199.0, 0.1216.0 | (0.1193.0; 0.1192.0) and (0.1202.0; 0.1201.0) | none |
| Carry-over evaluation reshaped | 24 | PARTLY. Final single pass (`carry-over-evaluation.md:224`), `--check-keys` (`merge-adversarial-shards.sh:1938`, `KEYS-SKIP` at `:1951`). The operator-scoped-only analyst and live-reads-with-party-round have no marker I could find (0 hits for `operator-scoped\|unscoped`). | 0.1192.0 | (0.1193.0; 0.1192.0) | none |
| Stories scripts and self-check | 25 | BUILT. `strategy-rows.sh`, `strategy-self-check.sh` (Kind vocabulary at `:17`, forward-only), `gen-round-briefs.sh --plan-file`. Repair-round cross shard in 0.1199.0, cross-finding fix in 0.1216.0. | 0.1192.0–0.1216.0 | (0.1193.0; 0.1192.0) | none |
| Architecture scripts | 26 | PARTLY. `architecture-prenonce.sh`, `architecture-close.sh`, `gen-architecture-index.js`, `snapshot-update.sh` exist. I did not confirm the trim refusal (only a comment at `:868` was seen) or the step-label fix. | 0.1192.0 | same | none |
| One commit per review round | 27 | BUILT. `join-remediator-shards.sh:2314-2327`, `era-token.sh:16`. Forward-only. | 0.1192.0 | same | none |
| Elicitation kept as its own round | 28 | NOT BUILT, decision | none | n/a | none |
| Item 22 (opportunities-report item 4d) | 22 (b261) | see item 22 row | | | |
| P1J closes pass-1 keys through the repair chain | follow-on | BUILT. `validate-adversarial-convergence.sh:4885`. Restart marker `ai-dlc-era-restart` (`era-token.sh:15`, `join-remediator-shards.sh:3462`). Part-to-block tie in 0.1246.0. | 0.1219.0, 0.1229.0, 0.1246.0 | (0.1220.0, 11-22 03:00; 0.1220.0, 11-22 03:30); 0.1229.0: (0.1237.0, 11-25 12:23; 0.1230.0, 11-22 17:44); 0.1246.0: (0.1250.0, 11-26 02:24; 0.1248.0, 11-26 01:31) | none |
| **BL-1166 (gate-1 pre-reviewer)** | | | | | |
| `pre-reviewer` dispatched by the dev before gate 1 | mechanism | BUILT. `core/team-roles/pre-reviewer.md`, `dev.md:254`, `implementation.md:241`, template `sonnet`/`low` at `settings.json.template:68-72`. | 0.1168.0 | (0.1177.0; 0.1177.0) | none |
| Write tools denied to `pre-reviewer`; invariant I22 | 1 | BUILT. Template `disallowedTools` and I22 at `scripts/validate-enforcement-map.sh:5200-5206`. Bash stays open. | 0.1199.0 | (0.1202.0; 0.1201.0) | none |
| Heading and status text corrected | 2 | BUILT (prose) | 0.1168.0 | n/a | none |
| Capture-commit check | 3 | WITHDRAWN (operator 2026-11-20). The check already existed. | none | n/a | none |
| Refuse a capture with a missing or placeholder head, or an empty section | 4 | BUILT. `validate-handoff-evidence.sh:668` marker, `:680`, `:1644`, `:1661`, `:2062`. | 0.1189.0 | (0.1191.0; 0.1189.0) | none |
| Prior role-key values replaced on a pull | 5 | BUILT. `settings-merge.sh:41-74`. | 0.1198.0 | (0.1198.0, 11-21 13:04; 0.1198.0, 11-21 13:58) | none |
| Outcome line | | OWED. Needs a sprint opened on 0.1168.0 or later. | | | |
| **BL-1030 (gate-3 rework skips)** | | | | | |
| Gate 1 after a gate-3 rework records GATE1-SKIP when the delta is records-only | 1 | BUILT. `gate-transition.sh:348` (`g1_after_g3`). | 0.1137.0 | (0.1177.0; 0.1177.0) | none |
| Gate 2 after a gate-3 rework records GATE2-SKIP, no class field | 2 | BUILT. `gate-transition.sh:384`, `partition-review-diff.sh --route-g3` at `:78`, `implementation.md:546`. | 0.1168.0 | same | none |
| `prior_file` walks past a skipped pass | 3 | BUILT. `gate-transition.sh:189,196`. | 0.1168.0 | same | none |
| Outcome line | | OWED. s321–s323 hold 0 seats over a records-only delta. No s323 rework ran on an engine at or above 0.1168.0. | | | |
| **BL-1167 (consumer push)** | | | | | |
| Consumer hook runs its tree steps concurrently and prints `step elapsed` | main fix | BUILT. `core/git-hooks/pre-push:71-304` (`PRESUITE_UNITS`), `step elapsed` at `:276,301`. | 0.1170.0 | (0.1177.0; 0.1177.0) | none |
| (a) Key the three keyable steps | a | NOT BUILT. Closed on measurement: they were never the longest step. | none | n/a | none |
| (b) Large-set bucket (2 runs, 3,438 s) | b | NOT BUILT, no work item. The entry says a skip on unchanged inputs cannot reach it. | none | n/a | none |
| (c) Update pushes | c | ATTRIBUTED only. No code change. | none | n/a | none |
| (d) `layer entries` costs less | d | BUILT (cost cut, no skip). `validate-layer-entries.sh` memo at `:340-362`. Skip deliberately not built. | 0.1263.0 | (no self-update row; 0.1265.0, 11-27 01:43) | none |
| **BL-1168 (subagent scripts)** | | | | | |
| `validate-spawn-ledger.sh` forks one `jq` less per row | 1 | BUILT. `pin_key_memo` at `:1381`, `effjoin` at `:1434`. | 0.1168.0 | (0.1177.0; 0.1177.0) | none |
| Delete dead `probe_effort` | D1 | BUILT, with one reservation. `probe_effort` appears 0 times in the script. Control: `pin_key` has 9 hits. | 0.1178.0 | (0.1191.0, 11-20 21:01; 0.1189.0, 11-20 19:43) | none |
| `wait-for-deliverable.sh` waiting vs checking split | 2 | NOT BUILT (nothing to change). The reading shows 97.5% is waiting. | n/a | n/a | none |
| `test-pytest-admission.sh` | 3 | Graph's own script, reading only | n/a | n/a | n/a |
| Outcome line | | OWED. The 11 s323 calls after the fix read 3.9 s a call. | | | |

**Where the 0.1177.0 dates do not fit.** `installed.py` shows the earliest self-update that carried 0.1168.0–0.1174.0 as 0.1177.0 on 11-20. The BL-1166 entry says graph's s323 reconcile commits `cc040a2cb` (11-19 12:03Z) and `e670e71ec` (12:25Z) already carried 0.1174.0, which the entry verified with `git show cc040a2cb:.claude/.ai-dlc-version`. Those commits are not in `installed.py`'s merge list, so for releases up to 0.1174.0 the entry's dates are the better evidence.

**Two items with no self-update row.** 0.1266.0 and 0.1279.0 have only a reconcile merge in `installed.py` (11-27 04:23 and 11-29 03:38). So their script changes were pulled only if a later self-update carried them. I did not trace that.

**(a) Decisions with no backlog item and no code.** I did not read sections 8, 9a or 9b of the opportunities report, so I cannot answer this part.

**(b) Built but not pulled.**
- 0.1279.0 (`ac_inproc`) reached graph only by the 11-29 03:38 reconcile.
- 0.1281.0 and 0.1280.0 are not in these entries.
- No item is built after 0.1281.0.

**Not read:** the opportunities report (sections 8, 9a, 9b), the CHANGELOG bodies, and `git show` of the release commits. The consumer-hook and fixture claims in the entries (`consumer-presuite-steps`, `check-24`, `remediator-shard-join` arms) were checked only for existence, not content. The `core/fixtures/` run results and measured figures in the entries are quoted from the entry, not re-derived.

Scratch files are in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/inventory.A4HHzR/` (`h5.out`, `h5b.out` to `h5h.out`).
