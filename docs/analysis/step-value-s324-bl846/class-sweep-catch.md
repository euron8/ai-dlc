# BL-846 class sweep: failure caught in graph sprint 324

Source: graph read only at HEAD 5b314162cc36c3bea262400850e6deb1854a0358 (working tree of `/Users/n8/git/graph`, files `docs/reviews/s324/1-2-qa-validation-p2.md` and `1-2-qa-validation-p3.md`). Both files are byte-identical at 4a66b7ce2 (`git diff --stat 4a66b7ce2 HEAD` over the two paths lists 0 files).

| Step | Failure caught | Source line |
|---|---|---|
| QA `## Class Sweep (HARD GATE)`, graph s324 story 1.2, pass 2 | Matic HODL control stubs: the sweep found the hand-authored external-read stub in `_matic_sweep` that pass 1 did not list; filed Important, and code review 1-2 p1 and p2 never name a stub | p2 line 52: "the class sweep found the same hand-authored external-read stub in `_matic_sweep`, which pass 1 did not"; p2 line 71: "#### Matic HODL control hand-authors three external-read stubs with no provenance or named exemption" |
| QA `## Class Sweep (HARD GATE)`, graph s324 story 1.2, pass 2 | Re-scoped slot0 and V4 quoter stubs: the same class in part 3 is a second Important finding, instances `test_s321_offramp_native_sizing.py:334` and `:336` and `test_s318_1_2_offramp_hodl_sweep.py:316`; pass 3 shows both resolved | p2 line 164: "#### Re-scoped S324 fixtures stand in for the slot0 and V4 quoter reads with hand-authored words, no provenance or named exemption"; p3 lines 260-269: "carried: Re-scoped S324 fixtures stand in for the slot0 and V4 quoter reads with hand-authored words, no provenance or named exemption — resolved" |
