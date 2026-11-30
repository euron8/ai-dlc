import json, sys, re
f = sys.argv[1]
n = 0
kinds = {}
for ln in open(f, errors="replace"):
    if "<task-id>" not in ln: continue
    try: r = json.loads(ln)
    except Exception: continue
    k = (r.get("type"), r.get("operation"))
    kinds[k] = kinds.get(k, 0) + 1
    if n < 2 and r.get("type") in ("queue-operation", "user"):
        n += 1
        print(json.dumps(r)[:700])
print(kinds)
