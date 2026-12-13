implementation-build reader, batch 285 (s325, s326 vs s324). Run: python3 -I <script>, EXTRACT_WIN_END=2026-12-12T20:00:00Z.
adm.py / adm4.py   admission-wall detector (s324 script, repointed); adm4 = broader token count. Output: control s324 REFUSED 23/32, s325 0, s326 0.
perstory.py        per-story spawn $ and seat counts by role (implementation, gate-validation[implementation], bug-investigation).
tl.py              per-story dispatch / dev-seat end / first gate / last seat / merge hours from t0.
anc.sh             merge time of each dev branch into the sprint branch (first-parent bisect, graph git, read-only).
br.sh, devdone.sh  dev-branch commit times (EST -> UTC), dev-report commit per story.
unb.py unb2.py unb3.py  validate-held-stories calls, verdict lines, UNBLOCKED story-N count (control AGED-HOLD story-N).
disp.py            dispatch-story.sh calls in lead sessions (crashes on records with no timestamp; first rows are right).
gaps.py standby.py dev-seat idle gaps (>300 s) and the cache-write tokens of the call that ends each gap.
reads.py agerr.py leadusd.py  implementation.md Reads, errored Agent calls, lead $ per step (s326).
gaps2.py win2.py txt.py seat.py  lead/subagent transcript windows used to name what a wait was.
