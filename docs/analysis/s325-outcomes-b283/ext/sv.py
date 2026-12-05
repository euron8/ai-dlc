import json, glob, os, collections
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
lo, hi = "2026-11-29T21:00:00Z", "2026-12-04T20:40:00Z"
keys = collections.Counter(); ctl = 0
rows = []  # (t, lead, version, type)
for p in glob.glob(ROOT + "/*.jsonl"):
    for line in open(p, errors="replace"):
        if "skill_version" not in line and "skillVersion" not in line:
            if '"timestamp"' in line: ctl += 1
            continue
        try: r = json.loads(line)
        except Exception: continue
        t = r.get("timestamp") or ""
        # find the key path
        def walk(o, path):
            if isinstance(o, dict):
                for k, v in o.items():
                    if k in ("skill_version", "skillVersion"):
                        yield path + "." + k, v
                    else:
                        yield from walk(v, path + "." + k)
            elif isinstance(o, list):
                for x in o: yield from walk(x, path + "[]")
        for kp, v in walk(r, r.get("type") or "?"):
            keys[kp] += 1
            if lo <= t <= hi and isinstance(v, str): rows.append((t, os.path.basename(p)[:8], v, kp))
print("timestamped lines w/o key (control):", ctl)
for k, c in keys.most_common(12): print("key", c, k)
# transitions per lead
last = {}
for t, l, v, kp in sorted(rows):
    if last.get(l) != v:
        print("trans", t, l, v, kp); last[l] = v
print("rows in window", len(rows))
