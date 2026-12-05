"""Every Bash call in the s325 window (paired by id) whose command or result mentions --seat-round, SEAT-ROWS or
SEAT-ROUND, or whose command runs gen-round-briefs.sh --round repair / --round party; prints time, caller, command head
and the matching result lines. Usage: python3 -I seat.py"""
import json, glob, os, re, datetime as dt
D = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
def ts(s): return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
LOt, HIt = ts("2026-11-29T22:01:02.570Z"), ts("2026-12-04T20:40:00Z")
uses, res = {}, {}
for f in glob.glob(D + "/**/*.jsonl", recursive=True):
    for line in open(f, errors="replace"):
        if '"tool_use"' not in line and '"tool_result"' not in line: continue
        try: r = json.loads(line)
        except Exception: continue
        t = r.get("timestamp")
        if not t or not (LOt < ts(t) <= HIt): continue
        c = (r.get("message") or {}).get("content")
        if not isinstance(c, list): continue
        for b in c:
            if not isinstance(b, dict): continue
            if b.get("type") == "tool_use" and b.get("name") == "Bash":
                uses[b["id"]] = (t, "/subagents/" in f, (b.get("input") or {}).get("command", ""))
            elif b.get("type") == "tool_result":
                cc = b.get("content")
                res[b.get("tool_use_id")] = cc if isinstance(cc, str) else " ".join(i.get("text", "") for i in (cc or []) if isinstance(i, dict))
rows = []
for i, (t, nested, cmd) in uses.items():
    out = res.get(i)
    if out is None: continue
    hit = ("--seat-round" in cmd or re.search(r"gen-round-briefs\.sh[^\n]*--round (repair|party)", cmd)
           or "SEAT-ROWS" in out or "SEAT-ROUND" in out)
    if not hit: continue
    lines = [l[:230] for l in out.splitlines() if re.search(r"SEAT-ROW|SEAT-ROUND|REFUSED|^rc=|exit", l)][:4]
    rows.append((t, "nested" if nested else "lead", re.sub(r"\s+", " ", cmd)[:260], lines))
for r in sorted(rows):
    print(r[0], r[1], "|", r[2]); [print("     >", l) for l in r[3]]
print("rows:", len(rows))
