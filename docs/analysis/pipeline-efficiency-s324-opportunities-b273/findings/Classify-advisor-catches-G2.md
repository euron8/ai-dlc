<!-- reply 2026-11-29T22:31:02.968Z -->

1) Classification

```
G2-00 | UNCLASSIFIABLE | - | redacted blob; lead's next push used --no-verify and was denied by a guard, not by advice
G2-01 | CAUGHT | JUDG | advice: re-dispatch prompts falsely called an override "operator-directed"; lead dropped the phrase and reused the series id
G2-02 | UNCLASSIFIABLE | - | advice is a truncated fragment plus search pointer; lead recovered it via ctx_search
G2-03 | ADJUSTED | - | four pre-close fixes; lead checked the code and found the note column is not carried into close, so the evidence ask changed
G2-04 | ADJUSTED | - | asked for H1/13/failure evidence and the snapshot fix; lead ran H1 (34 bindings, all present) and the claims held
G2-05 | ADJUSTED | - | advisor withdrew its own misquote claim; H1/902s checks all came out true; close later failed on row 13 (not in advice)
G2-06 | ADJUSTED | - | verify the validator and the sha first; lead ran help and close; close then refused on 14 unrecorded extension rows
G2-07 | CAUGHT | JUDG | lead's 917 scope reason contradicted the check text and H1 figure was carried from the story gate; lead re-ran and re-recorded
G2-08 | CAUGHT | JUDG | rows 12/14/15/26 cited a verdict that does not cover them; lead reset them and appended the 5-4 log section
G2-09 | ADJUSTED | - | "13/13 PASS" was unverified in transcript; lead verified on disk and it was true (false alarm)
G2-10 | ADJUSTED | - | on track; added a SKIP-row comparison against 003356; lead ran it and the rows matched
G2-11 | ADJUSTED | - | pressed on the 3a suppression and 903a; lead checked the exit-4 arm and filed a decision, still proceeding
G2-12 | CAUGHT | JUDG | 22 PASS hand-recorded where 26 PASS belonged; 13/17 missing and 917 SKIP wrong; lead re-recorded 26, 17 SKIP, 917 PASS
G2-13 | ADJUSTED | - | on track; record 13, stop beats, commit snapshot; lead did so (one TaskStop denied)
G2-14 | ADJUSTED | - | disclose the skipped G1, check the freeze, add reasons to SKIP rows; no wrong claim shown
G2-15 | ADJUSTED | - | advisor feared a mislabeled commit; lead inspected and the commit was a true marker (false alarm; touchpoint I)
G2-16 | CAUGHT | JUDG | 22 lead rows copied from 5-2, not evaluated for 5-1; lead admitted it and re-derived
G2-17 | CAUGHT | JUDG | rows had template defects and the brief's 930 scope was wrong; lead re-derived and filed a disclosure
G2-18 | CAUGHT | OTHER | 930 and XVH evidence strings were wrong and the verdict was never seen; lead re-ran checks and corrected both
G2-19 | CAUGHT | OTHER | adjudicator_agent_id in the verdict was fabricated; lead confirmed and sent a SendMessage for the fix
G2-20 | CAUGHT | OTHER | adjudicator id was a tool-use id and the H1 evidence claimed a run not made; lead fixed the id and ran drivability
G2-21 | ADJUSTED | - | challenged the series id; lead read the 26-row clause and its mint was correct (false alarm)
G2-22 | CAUGHT | OTHER | adjudicator dispatched-at row had the nonce time, not dispatch time; H1 base 50e95a6cb was not the 5-8 commit and the log text was wrong; lead corrected them
G2-23 | CAUGHT | OTHER | same gate-log errors and H1 base as G2-22 (lead found 50e95a6cb was a 5-1 record commit); corrections appended
G2-24 | UNCLASSIFIABLE | - | advice is a fragment ("take the branch copy") plus search pointer; touchpoint is a merge
G2-25 | CAUGHT | OTHER | coverage check ran on a directory and FAILed, yet a false pass was committed to the gate log; lead appended a CORRECTION and re-ran
G2-26 | CAUGHT | JUDG | lead rows 1-4 mirrored from 4-1 without running bodies; lead admitted it and started re-verifying
G2-27 | UNCLASSIFIABLE | - | fragment plus search pointer only; close then refused on rows 13 and H1
G2-28 | ADJUSTED | - | six cleanup steps; lead resolved the HARD_BLOCK entry and closed; close refused on unrecorded rows
G2-29 | CAUGHT | OTHER | hard_block_count of 6 was not derived and the true count was 4; lead rewrote the snapshot and retro to 4
```

2) Tally
- CAUGHT 14: JUDG 7 (01, 07, 08, 12, 16, 17, 26); OTHER 7 (18, 19, 20, 22, 23, 25, 29); SNAP, TRUNC and GIT 0.
- CAUGHT* 0.
- ADJUSTED 12 (03, 04, 05, 06, 09, 10, 11, 13, 14, 15, 21, 28).
- CONFIRMED 0.
- IGNORED 0.
- UNCLASSIFIABLE 4 (00, 02, 24, 27).

3) Hard-to-reverse harm prevented
- G2-12: the gate close would have used a hand-written 22 PASS, a missing 17 and 13, and a wrong 917 SKIP. The gate-log entry is append-only.
- G2-08: close would have carried rows 12/14/15/26 with a false verdict citation into the log.
- G2-16 and G2-26: close would have recorded 22 and 22+ PASS rows copied from another story's gate as evidence for a different story.
- G2-25: a false "coverage passed" claim was already committed to the gate log. The advice made the lead append a correction before close.

4) Advice about something other than a gate close
4 of 30: G2-00 (a push with --no-verify), G2-01 (a re-run of the `arms` command and re-dispatch), G2-15 (a touchpoint I merge), G2-24 (a merge).
