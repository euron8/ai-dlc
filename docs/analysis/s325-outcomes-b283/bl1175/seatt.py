"""First/last timestamp and count of executed lead party-seat dispatches (Brief: under party-briefs/, briefs/<step>-party/, rounds/<step>-party/ or briefs/<role>-<n|cross>.brief, role in architect/dev/pm/tea/sm) per step window, split at 0.1321.0's arrival 2026-12-01T19:11:36Z. Paired by id; is_error dropped."""
import json, glob, os, re, collections, datetime as dt
D = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
def ts(s): return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
a, b, cut = ts("2026-11-29T22:01:02.570Z"), ts("2026-12-04T20:40:00Z"), ts("2026-12-01T19:11:36Z")
PB = re.compile(r"(?m)^Brief:\s*\S*(party-briefs/|briefs/requirements-party/|rounds/architecture-party/|planning-artifacts/briefs/)(architect|dev|pm|tea|sm)-(\d+|cross)\.brief")
uses, res = {}, {}
for f in glob.glob(D + "/**/*.jsonl", recursive=True):
    if "/subagents/" in f: continue
    for line in open(f, errors="replace"):
        if '"tool_use"' not in line and '"tool_result"' not in line: continue
        try: r = json.loads(line)
        except Exception: continue
        t = r.get("timestamp")
        if not t or not (a < ts(t) <= b): continue
        c = (r.get("message") or {}).get("content")
        if not isinstance(c, list): continue
        for x in c:
            if not isinstance(x, dict): continue
            if x.get("type") == "tool_use" and x.get("name") in ("Agent", "Task"): uses[x["id"]] = (t, (x.get("input") or {}).get("prompt", "") or "")
            elif x.get("type") == "tool_result": res[x.get("tool_use_id")] = bool(x.get("is_error"))
g = collections.defaultdict(list)
for i, (t, p) in uses.items():
    if res.get(i) is not False: continue
    m = PB.search(p)
    if m: g[(m.group(1), "post-0.1321.0" if ts(t) >= cut else "pre-0.1321.0")].append(t)
for k in sorted(g): print(k, len(g[k]), min(g[k]), max(g[k]))
print("total", sum(len(v) for v in g.values()))
