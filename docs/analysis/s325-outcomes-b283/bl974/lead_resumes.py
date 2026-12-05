"""Every lead SendMessage whose paired tool_result reads "Resuming agent" (a resume of a finished subagent, no 300 s
cut), per sprint by the derived edges, with its summary and message head; flags a message that names a join/merge/
--sources refusal (REFUSED, refus, the join, the merge, --sources, --check-part).
usage: EXTRACT_WIN_END=... python3 -I lead_resumes.py
"""
import collections, glob, json, os, re
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
WIN_END = os.environ.get("EXTRACT_WIN_END") or "2099"
E = [("s323", "2026-11-12T13:45:38.211Z", "2026-11-20T04:17:36.019Z"), ("s324", "2026-11-20T04:17:36.019Z", "2026-11-29T22:01:02.570Z"),
     ("s325", "2026-11-29T22:01:02.570Z", WIN_END)]
def sp(t):
    for n, a, b in E:
        if a <= t < b: return n
    return "other"
REF = re.compile(r"refus|REFUSED|the join|the merge|--sources|--check-part|--check-shard", re.I)
cnt = collections.Counter(); rows = []; ctl = collections.Counter()
for p in sorted(glob.glob(ROOT + "/*.jsonl")):
    uses = {}
    for l in open(p, errors="replace"):
        if "SendMessage" not in l and "Resuming agent" not in l: continue
        try: r = json.loads(l)
        except Exception: continue
        t = r.get("timestamp") or ""
        if not t or t > WIN_END: continue
        c = (r.get("message") or {}).get("content")
        if not isinstance(c, list): continue
        for x in c:
            if not isinstance(x, dict): continue
            if x.get("type") == "tool_use" and x.get("name") == "SendMessage":
                uses[x["id"]] = (t, x.get("input") or {})
            elif x.get("type") == "tool_result" and x.get("tool_use_id") in uses:
                cc = x.get("content"); cc = cc if isinstance(cc, str) else json.dumps(cc)
                t0, inp = uses.pop(x["tool_use_id"])
                if "Resuming agent" in cc and not x.get("is_error"):
                    msg = inp.get("message") if isinstance(inp.get("message"), str) else json.dumps(inp.get("message"))
                    s = sp(t0); f = bool(REF.search(msg or ""))
                    cnt[(s, f)] += 1
                    for w in ("2026-11-23T18:29", "2026-11-25T14:5"):
                        if t0.startswith(w) and f: ctl[w] += 1
                    if s == "s325": rows.append((t0, os.path.basename(p)[:8], inp.get("to"), f, (inp.get("summary") or "")[:80], (msg or "")[:260].replace("\n", " ")))
for r in sorted(rows): print("%s %s to=%s refusal-text=%s | %s | %s" % r)
print("control s324 refusal-text resumes (recorded 6 at 2026-11-23T18:29:51Z, 4 at 2026-11-25T14:56:00Z):", dict(ctl))
print({"%s refusal-text=%s" % k: v for k, v in sorted(cnt.items())})
