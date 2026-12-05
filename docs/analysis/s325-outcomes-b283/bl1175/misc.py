"""(a) 8e: s325-window Bash results carrying 'PRECHECK ANSWERED' and, as positive control, any 'PRECHECK' line, from
requirements-bookkeeping.sh calls; (b) 8a: distinct (step, role, n) of executed lead party-seat dispatches. Paired by id."""
import json, glob, os, re, collections, datetime as dt
D = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
def ts(s): return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
a, b = ts("2026-11-29T22:01:02.570Z"), ts("2026-12-04T20:40:00Z")
PB = re.compile(r"(?m)^Brief:\s*\S*(party-briefs/|briefs/requirements-party/|rounds/architecture-party/|planning-artifacts/briefs/)(architect|dev|pm|tea|sm)-(\d+|cross)\.brief")
uses, res = {}, {}
for f in glob.glob(D + "/**/*.jsonl", recursive=True):
    nested = "/subagents/" in f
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
            if x.get("type") == "tool_use": uses[x["id"]] = (t, nested, x.get("name"), x.get("input") or {})
            elif x.get("type") == "tool_result":
                cc = x.get("content"); res[x.get("tool_use_id")] = (bool(x.get("is_error")), cc if isinstance(cc, str) else " ".join(i.get("text", "") for i in (cc or []) if isinstance(i, dict)))
pc = collections.Counter(); ans = []
seat = collections.Counter()
for i, (t, nested, name, inp) in uses.items():
    if i not in res: continue
    err, out = res[i]
    if name == "Bash" and "requirements-bookkeeping" in inp.get("command", ""):
        for l in out.splitlines():
            if "PRECHECK" in l:
                pc[re.sub(r"\d+", "#", l.strip())[:60]] += 1
                if "PRECHECK ANSWERED" in l: ans.append((t, l.strip()[:200]))
    if name in ("Agent", "Task") and not err and not nested:
        m = PB.search(inp.get("prompt", "") or "")
        if m: seat[(m.group(1), m.group(2), m.group(3))] += 1
print("PRECHECK line shapes in requirements-bookkeeping results:"); [print(" ", v, k) for k, v in pc.most_common(12)]
print("PRECHECK ANSWERED lines:", len(ans)); [print(" ", x) for x in ans[:10]]
print("party seat dispatches:", sum(seat.values()), " distinct (brief dir, role, n):", len(seat), " seats dispatched more than once:", sum(1 for v in seat.values() if v > 1))
