"""(1) Bash calls in the s325 window whose command names architecture-party-repair or carry-over party repair dirs
together with gen-round-briefs; (2) every REFUSED line in a join-remediator-shards result, classified by whether it
names a seat row/spawn-ledger row. Paired by id. Usage: python3 -I seat2.py"""
import json, glob, os, re, collections, datetime as dt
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
                uses[b["id"]] = (t, (b.get("input") or {}).get("command", ""))
            elif b.get("type") == "tool_result":
                cc = b.get("content")
                res[b.get("tool_use_id")] = cc if isinstance(cc, str) else " ".join(i.get("text", "") for i in (cc or []) if isinstance(i, dict))
print("== (1) gen-round-briefs calls naming a party repair")
for i, (t, cmd) in sorted(uses.items(), key=lambda kv: kv[1][0]):
    if i not in res: continue
    for m in re.finditer(r"gen-round-briefs\.sh[^\n;&|]*", cmd):
        g = m.group(0)
        if "party" in g and "--round repair" in g.replace("\\\n", " ").replace("\\ ", " ") or ("party-repair" in g):
            seat = [l for l in res[i].splitlines() if "SEAT-" in l or "REFUSED" in l][:2]
            print(t, re.sub(r"\s+", " ", g)[:220], "||", seat)
print("\n== (2) REFUSED lines in join-remediator-shards results")
c = collections.Counter(); ex = {}
for i, (t, cmd) in uses.items():
    if i not in res or "join-remediator-shards" not in cmd: continue
    for l in res[i].splitlines():
        if "REFUSED" not in l: continue
        k = ("seat/ledger" if re.search(r"seat|spawn-ledger|ledger row|mark_file", l, re.I) else "other", re.sub(r"[0-9a-f]{7,}|\d+", "#", l)[:110])
        c[k] += 1; ex.setdefault(k, t)
for k, v in sorted(c.items()): print(v, ex[k], " | ".join(k))
