"""Pipeline-only (step != pre-step) ask rows per sprint from ask_split.py output; usage: python3 -I pipe972.py ask_split.out"""
import sys, collections
rows = [l.rstrip("\n").split("\t") for l in open(sys.argv[1])]
hdr = None
for r in rows:
    if r and r[0] == "sprint": hdr = r; break
ix = {n: i for i, n in enumerate(hdr)}
print("header cols", len(hdr), [n for n in hdr])
agg = collections.defaultdict(lambda: collections.Counter())
for r in rows:
    if not r or not r[0].startswith("s3") or len(r) < len(hdr) - 1 or not r[1].startswith("20"): continue
    sp = r[0]
    for pop in ("all", "pipeline"):
        if pop == "pipeline" and r[ix["step"]] == "pre-step": continue
        a = agg[(sp, pop)]
        a["asks"] += 1; a["wait"] += float(r[ix["wait_min"]])
        a["held"] += int(r[ix["held_at_ask"]] != "0"); a["disp"] += int(r[ix["dispatched_at_ask"]] != "0"); a["adj"] += int(r[ix["adj_dispatch"]] != "0")
        if r[ix["bucket"]] == "FINISHED-INSIDE": a["fi_n"] += 1; a["fi_min"] += float(r[ix["wait_min"]])
for sp in ("s320", "s321", "s322", "s323", "s324"):
    for pop in ("all", "pipeline"):
        a = agg[(sp, pop)]
        print(f"{sp} {pop:8} asks {a['asks']:3d} wait {a['wait']/60:5.1f} h  held>0 {a['held']}  dispatched {a['disp']}  ADJ {a['adj']} ({100*a['adj']/max(1,a['asks']):.1f}%)  FINISHED-INSIDE {a['fi_n']} asks {a['fi_min']:.0f} min ({100*a['fi_min']/max(1,a['wait']):.0f}%)")
