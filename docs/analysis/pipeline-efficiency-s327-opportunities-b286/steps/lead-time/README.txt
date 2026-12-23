build.py: patched extract.py (eff tree) -> x/rec.jsonl;  lib.py -> lib.pkl, lib.out (class hours)
p1.py -> p1.out (per sprint/step, model speed);  split.py (stdout: active split, agent overlap)
load.py -> s327.pkl (tool inputs/results);  err.py -> err.out;  model.py, think.py, grow.py (stdout)
classify.py -> classify.out, cls.pkl (activity classes a-i, refusal spans);  fold.py, bsub.py (stdout)
comp.py -> comp.out (compactions, context fill);  waste.py -> waste.out;  long.py, sn.py, cmp.py (stdout)
hooks.py -> hooks.out;  ag*.py dispatch refusals;  pf.py pause flag;  usd.py (stdout)
rollx/roll.py (LOCAL list extended) -> roll_fixed.txt
Order: build.py, lib.py, load.py, classify.py, then the rest. EXTRACT_WIN_END=2026-12-23T06:00:00Z
