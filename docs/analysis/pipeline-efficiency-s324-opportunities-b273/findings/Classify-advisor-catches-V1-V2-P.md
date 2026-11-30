<!-- reply 2026-11-29T22:31:40.934Z -->

Records are classified from the visible, truncated text. Several ADVICE fields are cut off, so classes lean on what the lead did next.

**(1) Table**

VPR-00 | V1 | CAUGHT | OTHER | advice said the snapshot's "10 ESCALATED lines" was wrong (the join printed 0) and the "54 entries"/sha were never derived; lead re-derived and corrected | TP-MISTAG (pre-push consult)
VPR-01 | V2 | ADJUSTED | - | advice was to dispatch a remediator and not run pass 3; lead's plan unseen, it then checked git state and escalations | TP-OK
VPR-02 | V1 | ADJUSTED | - | lead's "spec-join 17/17" was unseen; re-run confirmed it | TP-OK
VPR-03 | V1 | ADJUSTED | - | advice was to confirm the p2 verdict on disk; it read MET, as the lead had assumed | TP-MISTAG (pre-dispatch orientation)
VPR-04 | V2 | CONFIRMED | - | "diagnosed correctly"; the planned remediator chain-block dispatch went ahead | TP-OK
VPR-05 | V1 | CAUGHT | JUDG | lead was about to correct the operator's answer record; advice said re-ask via AskUserQuestion, and the lead dropped the rewrite | TP-MISTAG (before repair writers)
VPR-06 | V1 | ADJUSTED | - | its checks added a missing INVOCATION line to the briefs, but the advice named no error; the advisor's own sha assumption was wrong | TP-OK
VPR-07 | V1 | CAUGHT | JUDG | lead judged "all five checks pass"; the advice showed the slug was undecided and b4's guard decision unrecorded; lead then picked a slug | TP-OK
VPR-08 | V1 | CAUGHT | OTHER | wrong evidence path and a contradicting Action clause in the lead's new backlog entry; both fixed by Edit | TP-OK
VPR-09 | V1 | ADJUSTED | - | commit first and verify the second close; chain verified OK | TP-OK
VPR-10 | V1 | CAUGHT | JUDG | seven sealed lane parts hand-edited (breaks the seal and the no-lead-repair rule); lead then fixed a self-contradiction and ran the part checker | TP-OK
VPR-11 | V1 | ADJUSTED | - | lead had read only 55 of 107 diff lines; the rest read clean | TP-OK
VPR-12 | V1 | ADJUSTED | - | the duplicate seal was prose, so a false alarm | TP-OK
VPR-13 | V1 | ADJUSTED | - | validate parts record, re-check cites, set the lane row; all fine | TP-OK
VPR-14 | V1 | ADJUSTED | - | lead's "validator OK" was unseen; re-run was green | TP-OK
VPR-15 | V1 | ADJUSTED | - | rc was tail's status; real rc was also 0 | TP-OK
VPR-16 | V1 | ADJUSTED | - | the retraction the advice called wrong was the advisor's own; the missed G1 consult was only logged | TP-OK
VPR-17 | V1 | CAUGHT | JUDG | lead's brief told the reviewer to commit review files, breaking the 5-3 freeze; delta was docs-only, so a retro finding was recorded | TP-MISTAG (adjudicator and QA-merge point)
VPR-18 | V1 | CAUGHT | JUDG | lead was about to dispatch p2 with the serial lane unfinished (SERIAL-REQUIRED 7); it dispatched the serial remediator first (one advisor claim, "PC unfiled", was wrong) | TP-OK
VPR-19 | V1 | ADJUSTED | - | irreversible-merge consult; lead checked the hold scope and it was correct | TP-MISTAG
VPR-20 | V1 | ADJUSTED | - | advice was stale (the completion notification had arrived); verified 2 lines, validator 0, sha semantics fine | TP-OK
VPR-21 | V2 | CAUGHT | JUDG | lead had committed "F-7 deferred per Rule 7" while the validator said no successor is declared; also record misnamed; lead retracted and redispatched | TP-OK
VPR-22 | V2 | CAUGHT | JUDG | lead leaned to stamp on exit 0 while K2 was PENDING on unreviewed bytes; stamp withheld, p3 planned | TP-MISTAG (V1, not a verdict/validator conflict)
VPR-23 | V1 | CAUGHT | JUDG | lead was weighing a stamp after repair-p3 moved the bytes; advice said p4 is owed and a second reopen record is needed; lead wrote the resolution-p4 record and dispatched p4 | TP-OK
VPR-24 | P | CAUGHT | OTHER | lead's "hook classified it as (c)" was inaccurate and the open item had wrong flags (`--out`, `--shards-dir`); both corrected | TP-MISTAG (pre-push)
VPR-25 | P | CAUGHT | OTHER | the dev was still on the superseded "don't change the test" instruction after the operator ruled; lead relayed the ruling and fixed the snapshot | TP-MISTAG (R consult)
VPR-26 | V2 | CAUGHT | JUDG | lead's STORY-BIND control was non-discriminating and QA PASS was non-final; lead sent 4-1 to rework and rebuilt the control | TP-OK
VPR-27 | P | CAUGHT | OTHER | lead's recorded timestamps were wrong, one citation was unbacked, and the beat used a late `--since`; lead fixed all three | TP-OK
VPR-28 | V2 | UNCLASSIFIABLE | - | advice is a search pointer only; lead had already seen its restore ruling was wrong | TP-OK
VPR-29 | P | ADJUSTED | - | advice was to add the In-Flight and failure rows; advisor said P is due at beat 2, not now | TP-MISTAG
VPR-30 | P | ADJUSTED | - | advice was to put the operator question through AskUserQuestion and record the strategy-ID ruling | TP-OK

**(2) Tally**

V1-tagged (20 records):
- CAUGHT: 8 (JUDG 6: 05, 07, 10, 17, 18, 23; OTHER 2: 00, 08)
- ADJUSTED: 12
- Zero for CAUGHT*, CONFIRMED, IGNORED and UNCLASSIFIABLE. Zero CAUGHT of the SNAP, TRUNC and GIT sub-classes.
- TP-OK 15, TP-MISTAG 5 (00, 03, 05, 17, 19)

V2-tagged (6 records):
- CAUGHT: 3 (JUDG: 21, 22, 26)
- ADJUSTED 1 (01)
- CONFIRMED 1 (04)
- UNCLASSIFIABLE 1 (28)
- TP-OK 5, TP-MISTAG 1 (22)

P-tagged (5 records):
- CAUGHT: 3 (OTHER: 24, 25, 27)
- ADJUSTED 2 (29, 30)
- TP-OK 2 (27, 30), TP-MISTAG 3 (24, 25, 29)

All 31: CAUGHT 14, ADJUSTED 15, CONFIRMED 1, UNCLASSIFIABLE 1.

**(3) Hard-to-reverse harm prevented**
- VPR-18: a premature adversary p2 dispatch on a repair record whose serial lane was unfinished. It would have wasted a pass.
- VPR-22: stamping provenance on bytes no pass had reviewed (K2 PENDING).
- VPR-23: the same stamp-on-unreviewed-bytes error, this time after the repair-p3 move.
- VPR-21: a MET verdict accepted although the validator FAILed; F-7 had been "deferred" with no successor declared.
- VPR-10: seven hand-edited sealed lane parts about to be committed with their seals broken.
- VPR-05: a rewrite of the operator's own answer record.

**(4) Touchpoint firing**
Marked per row above. Of the V1 tags, 15 of 20 were real "after a repair joined, before the next pass" calls. The five mistags were a pre-push consult, an orientation consult, a pre-repair-dispatch consult, an adjudicator/QA-merge consult and an irreversible-merge consult. V2 fired for real in 5 of 6; VPR-22 was a V1-type consult. P fired for real in only 2 of 5; two of the three mistags were pre-push or R consults, and VPR-29 consulted at beat 1 although the advisor said P is due at beat 2.
