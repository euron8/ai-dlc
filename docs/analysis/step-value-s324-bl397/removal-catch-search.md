# BL-397 removal: failure caught by the removed shares in graph sprints 321 to 324

Source: graph read only at 5b314162cc36c3bea262400850e6deb1854a0358, files `docs/reviews/s321/4.1-code-review.md:200-215`, `docs/reviews/s321/4-3-qa-validation.md:50-65`, `docs/reviews/s324/5-9-code-review.md:115-130`, `_bmad-output/implementation-artifacts/s324/gate-sprint-review-repair-p1.md:163-264` and `_bmad-output/implementation-artifacts/s324/gate-log-archive.md:2300-2300`, plus the s321 to s324 review, escalation, retro and implementation artifacts BL-397 and BL-1288 record as read.

Search: every fire of a removed share in those sprints, each read for whether it caught a defect in the product. Every fire was record-only.

| Removed share | Failure caught | Source line |
|---|---|---|
| BL-397: Pre-Flight item (c), the evidence-section scaffold | none | s321 `4-3-qa-validation.md:58` Strategy Test IDs rows citing node ids that do not collect; fixed record-only ("The fix is record-only") |
| BL-397: `dev.md` `## QA Handoff Evidence` bullet 3, the four evidence sections at level 2 | none | the same s321 record-only finding; no product defect found behind any fire (BL-397, batch 276 V close) |
| BL-397: arm (i) HEADING-DEMOTED of `validate-handoff-evidence.sh` | none | `grep -rIl heading-demoted` over graph `_bmad-output/implementation-artifacts/s321` to `s324` (read-only working tree; HEAD is a carry-over branch, so the files are the record) returns 0 files, against 33 files carrying `REFUSED` and 81 naming `validate-handoff-evidence` in the same directories as controls; the refusal text appears only in `.claude/skills/ai-dlc/steps/implementation.md` and the two 2026-10 `ai-dlc-update` fixture logs, which are not sprint records |
| BL-397: code-review baseline-fixture sweep | none | s321 `4.1-code-review.md:209` (control found, no fixture broken) and s324 `5-9-code-review.md:123` (no fixture names the handler) |

Not a removed share: Check 21 (BL-398, removal filed as BL-1288). Its s324 sprint-review pass 1 FAIL is adjacent to the evidence-section scaffold and is recorded here only because the earlier batch 274 note first read no Check 21 failure. Sources: `gate-sprint-review-repair-p1.md:163-264` and `gate-log-archive.md:2300`: 6 rows re-pointed and 11 re-kinded in story files and test-strategy.md only, no node invented; pass 2 passed. The class is record-only.
