<!-- reply 2026-11-29T22:30:55.485Z -->

| Record | Class | Sub | Evidence |
|---|---|---|---|
| G1-00 | CONFIRMED | | Advice says on track, stop reading and run gate entry; lead did so. |
| G1-01 | CAUGHT | TRUNC | Lead claimed the domain file lines 1-540 were read after compaction; it re-read in compliant chunks. |
| G1-02 | ADJUSTED | | Arms next, plus 917 and 902s checks. Lead armed and inspected. |
| G1-03 | CAUGHT | JUDG | Repair record lacked `remediator_agent_id`. Lead was about to re-arm and resumed the remediator instead. |
| G1-04 | ADJUSTED | | Pre-grade check 29 and verify the close. Lead verified; no wrong claim shown. |
| G1-05 | CAUGHT | TRUNC | Lead's "fully re-read" claim was false because reads were elided. It switched to disclosure and ran the scans. |
| G1-06 | ADJUSTED | | Seals and chain re-verified. The stale fences it found were disclosed; no wrong claim. |
| G1-07 | CAUGHT | OTHER | Lead's verification bullet had the wrong HEAD sha, and the In-Flight row was stale. Lead corrected both. |
| G1-08 | CAUGHT | JUDG | Advice says the merge-regression check was wrong, with 5-2 ungated work pulled in. Lead re-checked and recorded the fact. |
| G1-09 | ADJUSTED | | Lead checked all three recovery claims and all were true (false alarm). |
| G1-10 | CAUGHT | JUDG | `last_completed_step_file` was set wrongly and the 914 count excluded 6824. Lead fixed the durable fields. |
| G1-11 | CAUGHT | OTHER | Merge conflict left stale gate1/2/3 fields on a done story. Lead dropped them. The "skipped consult" charge was false. |
| G1-12 | ADJUSTED | | Housekeeping and stop-filler advice; lead did it and armed. |
| G1-13 | CAUGHT | JUDG | Lead was about to ack F-1 by assertion ("AC13 covers it"). Lead read AD-19 1(b) first and then recorded the decision. |
| G1-14 | ADJUSTED | | Clean the tree, derive the base; lead complied, no error held. |
| G1-15 | CAUGHT | JUDG | The 5-6 adjudicator brief carried a wrong 930 diff-scope rationale. Lead re-derived it and sent a correction. |
| G1-16 | ADJUSTED | | Verify freeze advances and disclose them; verified and fine. |
| G1-17 | CAUGHT | OTHER | Two unchecked gate-log claims plus plans stale after the rework. Lead then verified the carried lists and found plans re-minted. |
| G1-18 | ADJUSTED | | Verify tip and spot-check rework coverage; all held. |
| G1-19 | ADJUSTED | | Spot-check incomplete, so lead completed it; transition already armed. |
| G1-20 | CAUGHT | JUDG | "Repair landed" was unverified, and gate 3 reads the worktree story copy, so the lead-checkout repair was in the wrong place. Lead re-planned. |
| G1-21 | CAUGHT | OTHER | Conventions lines 870 and 877 contradicted the new text. Lead tightened them before commit. |
| G1-22 | ADJUSTED | | Audit the `--ours` rebase and re-run gates together. Lead audited and found nothing wrong. |
| G1-23 | CAUGHT | OTHER | The draft gate-log entry had an unsupported `--record-run` claim. Lead dropped it. Two other advisor charges were false. |
| G1-24 | CAUGHT | JUDG | Misattributed "re-scoped by operator decision" wording sat in the ACs and commit. Lead sent a remediator before freezing. |
| G1-25 | UNCLASSIFIABLE | | Advice is only a `ctx_search` pointer. |
| G1-26 | ADJUSTED | | Lead's own `--check-serial` confirmed APPROVED. Missing gate-log entries were added. |
| G1-27 | ADJUSTED | | Preflight found a one-blank-line DAR difference. Lead re-folded; it had made no wrong claim. |
| G1-28 | ADJUSTED | | Freeze proof and row verification passed. |
| G1-29 | ADJUSTED | | Don't start a second transition; the late G1 consult was logged. |

**Tally**
- CAUGHT 14: JUDG 7 (03, 08, 10, 13, 15, 20, 24), OTHER 5 (07, 11, 17, 21, 23), TRUNC 2 (01, 05), SNAP 0, GIT 0.
- ADJUSTED 14.
- CONFIRMED 1.
- UNCLASSIFIABLE 1.
- CAUGHT* 0.
- IGNORED 0.

**Hard-to-reverse harm prevented**
- G1-20: the repair would have been committed only in the lead checkout, but Check 6 reads the worktree copy. A re-armed gate would have burned another adjudication pass on a false pass or fail.
- G1-15: a wrong 930 scope in the adjudicator brief would have gone into the sealed gate verdict.
- G1-03: re-arming without `remediator_agent_id` would have bounced gate close and wasted a full adjudication.

**Touchpoint mis-tags**
At least 9 of the 30 are about something other than gate entry: G1-09 (recovery verification), G1-10 (story gate close and retro fields), G1-11 (merge consult), G1-13 (1-2 join), G1-15 (5-6 brief fix), G1-20 (V1 after repair), G1-23 (gate-log append), G1-26 (gate-log gaps), G1-28 (verdict logging). G1-25 is unclassifiable and also reads as a V2 consult.
