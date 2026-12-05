import json, sys, collections
O = "/private/tmp/claude-501/s/654607012075/scratchpad/ext325/out"
segs = [json.loads(l) for l in open(O + "/segs.jsonl")]
units = [json.loads(l) for l in open(O + "/units.jsonl")]
c = collections.defaultdict(lambda: collections.Counter())
for s in segs:
    c[s.get("sprint")]["seg_rows_" + s["kind"]] += 1
    c[s.get("sprint")]["lines_" + s["kind"]] += s.get("lines", 0)
for u in units:
    c[u.get("sprint")]["units_" + u["kind"]] += 1
try:
    for l in open(O + "/spawns.jsonl"):
        r = json.loads(l); c[r.get("sprint")]["spawns"] += 1
except FileNotFoundError: pass
cols = ["units_lead", "units_sub", "seg_rows_lead", "seg_rows_sub", "lines_lead", "lines_sub", "spawns"]
print("sprint", *cols, sep="\t")
for k in sorted(c, key=lambda x: (x is None, x or 0)):
    print(k, *[c[k][x] for x in cols], sep="\t")
print("--- s325 lead segments by step (first, last, unit)")
st = collections.defaultdict(list)
for s in segs:
    if s["kind"] == "lead" and s.get("sprint") == 325:
        st[s["step"]].append((s["first"], s["last"], s["unit"][:8], round(s.get("active", 0) / 3600, 2)))
for k, v in sorted(st.items(), key=lambda kv: min(x[0] for x in kv[1])):
    print(k, "first", min(x[0] for x in v), "last", max(x[1] for x in v), "units", sorted({x[2] for x in v}), "active_h", round(sum(x[3] for x in v), 2))
