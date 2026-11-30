step-impl-gates scratch (read only analysis of graph s321-s324)
old/*.py            previous run's scripts, sprint lists extended to 324 (story_gates -> plans.tsv, reviews.tsv, trans.tsv; tiers, finding_mix, pass1_pairs, shard_yield); runall.out
g3_checks.324.out   gate-3 verdict rows per check, s321-s324 (old/g3_checks.py)
seats.py/seats.tsv  gate seats and $ at 1h and 5m (control: recomputed 1h == spawns.usd)
storyfix.py         story id for seats from the dispatch brief; seats2.tsv
timeline.py/.out    per-story intervals (J), lead-session coverage
final.py            passes per story, $ per story, shards per wave, rework idle
refusals.py         dispatch-guard refusals of Agent calls (refusals.324.out)
admission.py        suite-admission waits per seat role
gtcalls.py          executed gate-transition.sh calls, latency, refused
segs324.py, classes_tab.py, steps_tab.py, tools_tab.py  lead time/call tables
leadwin.py, agentres.py  lead tool calls in a UTC window / Agent results
finds.py            C/I findings per review file
sendmsg.py, asks.py, desc.py  SendMessage recipients, AskUserQuestion, seat descriptions
