import json, glob, os, re, collections
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
UNITS = ["e201e5fc", "21a8328e", "2613b5ec", "6f6d316f", "bb2caaf5", "bc951132", "f4f0c775", "02fa396f", "038453ec", "e1805468"]
SV = re.compile(r"skill_version[\"']?\s*[:=]\s*[\"']?(0\.1\d\d\d\.0)")
hits = []
ctl = 0
for u in UNITS:
    for p in glob.glob(ROOT + "/" + u + "*.jsonl"):
        for line in open(p, errors="replace"):
            if "0.13" in line: ctl += 1
            if "skill_version" not in line: continue
            try: r = json.loads(line)
            except Exception: continue
            t = r.get("timestamp") or ""
            if t > "2026-12-04T20:40:00Z": continue
            vs = sorted(set(SV.findall(line)))
            hits.append((t, u, r.get("type"), ",".join(vs) or "-"))
print("control: lines carrying '0.13' in these leads:", ctl)
print("lines carrying skill_version (<=WIN_END):", len(hits))
last = {}
for h in sorted(hits):
    if h[3] == "-": continue
    if last.get(h[1]) != h[3]:
        print(*h); last[h[1]] = h[3]
print("by unit:", collections.Counter((h[1], h[3]) for h in hits).most_common(40))
