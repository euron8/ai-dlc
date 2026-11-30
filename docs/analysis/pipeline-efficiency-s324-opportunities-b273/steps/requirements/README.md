# step-requirements scratch
- a1.py -> a1.out: spawns by step/role per sprint, s324 time order.
- a2.py -> a2.out: lead segments and class split s321-s324.
- a3.py -> a3.out, a4.py -> a4.out: mislabelled elicitation spawns (pre-step / unjoined).
- usd.py -> usd.out: step dollars at 1h, 5m, tiered cache-write rates.
- phase.py -> phase.out: per-phase spawns, agent-min, dollars, s324 and s323.
- ask.py -> ask324.out: AskUserQuestion calls and answer times.
- tl.py -> tl324.out: lead timeline (spawns, bash, reads).
- pre.py -> pre.out: bookkeeping precheck results and command counts.
- disp.py -> disp.out: repair dispositions by severity.
- relay.py -> relay.out: inline-relay check.
- art/, party/: fetched s324 records and party seat files; findings.md: full findings.
Several outputs were first viewed inline; all were produced by these scripts. Figures from the grep counts of finding headings (party/ and art/) were taken inline with bash loops, not saved as a script.
