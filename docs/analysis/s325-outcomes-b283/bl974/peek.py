import json, re, sys
for l in open(sys.argv[1]):
    r = json.loads(l)
    if sys.argv[2] in r["result"] or sys.argv[2] in r["t"]:
        print("===", r["sprint"], r["t"], r["session"], r["id"], r["is_error"])
        print("CMD:", r["cmd"][:500])
        for x in re.findall(r"[^\n]*REFUSED:[^\n]*", r["result"]): print("  ", x[:300])
