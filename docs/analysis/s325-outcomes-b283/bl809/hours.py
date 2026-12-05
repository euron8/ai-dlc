import sys, os
# usage: hours.py <scripts root> <out dir>
SR, OUT = sys.argv[1], sys.argv[2]
sys.path.insert(0, SR + "/pipeline-efficiency-s317-s322/scripts")
sys.path.insert(0, SR + "/pipeline-efficiency-s317-s320/scripts")
import bl812_rederive as B
ST = {319: 20, 323: 18, 324: 19}
IMPL = ("implementation", "gate-validation[implementation]")
for sp in (319, 323, 324):
    try: ps = B.per_step(OUT, sp)
    except Exception as e: print(sp, "ERR", e); continue
    imp = sum(v[0] + v[1] for k, v in ps.items() if k in IMPL)
    tot = sum(v[0] + v[1] for v in ps.values())
    keys = sorted(k for k in ps if 'implementation' in k)
    print("s%d impl+gate[impl] machine h/story %.4f (labels %s); whole pipeline %.4f; other steps %.4f" % (
        sp, imp / ST[sp], keys, tot / ST[sp], (tot - imp) / ST[sp]))
# gap-inclusive from steps.csv: elapsed column
import csv
cols = None
for sp in (319, 323, 324):
    el = 0.0
    for r in csv.DictReader(open(os.path.join(OUT, "steps.csv"))):
        cols = cols or list(r.keys())
        if r["bucket"] != "pipeline" or int(r["sprint"]) != sp or r["step"] not in IMPL: continue
        el += float(r.get("elapsed_h") or r.get("el_h") or 0)
    print("s%d impl+gate[impl] gap-inclusive h/story %.4f" % (sp, el / ST[sp]))
print("steps.csv columns:", [c for c in cols if c.endswith("_h")])
