step-gate-validation scripts (python3 -I; outputs *.out beside)
gatetab.py  per-gate lead min/calls/compactions/gate-file reads, s321-s324 (gatetab.out; gatetab_off.py = old instrument control)
verd.py, fails.py, chk.py  adjudication verdict.json tallies, FAIL evidence, per-check evals (verd.out, fails.out, chk.out)
nw.py  nonce-to-verdict minutes
spw2.py, spw3.py  gate-adjudicator/remediator spawns per gate
gcalls.py + cnt.sh/cnt2.sh/refus.sh  gate-script calls and refusals in gate windows
grres.py  GATE-RUN/GATE-RESULT lines; den.py advisor-gate denial delay
met.py, met3.py  gate-metrics.jsonl tallies; reads.py gate-file reads by file; adv.py advisor calls
grun.sh gate-run dir spans; eng*.sh engine facts (arms files, validators, release log)
Not reproduced: previous report's 1,440 lead calls (different call definition).
