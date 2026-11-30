"""Scratch copy of bash_by_sprint.py's pairing rule (outcome-c). Differences: sprint edges read from
out.efQCR6/edges.tsv (the extractor's derived edges) instead of extract.py's EDGES literal; keeps
is_error, the session path and the command; keeps only calls whose command matches PAT; window 2026-11-12 .. pin.
Emits one JSON line per paired Bash call."""
import collections, datetime as dt, glob, json, os, re, sys
SP = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad"
EDGES = []
for l in open(SP + "/out.efQCR6/edges.tsv").read().splitlines()[1:]:
    p = l.split("\t")
    EDGES.append((p[1], int(p[0])))
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
WIN_START = "2026-11-08T20:00:00Z"
WIN_END = "2026-11-29T22:00:00Z"
PAT = re.compile(r"pull\.sh|deploy-validate-run|retro-close|retro-open|retro-gate|sprint-integration-check|sprint-review-seats|check-sprint-review-verdicts|gate-run\.sh|emit-report|apply\.sh|reconcile/")
def sprint_of(t):
    for e, n in EDGES:
        if t < e: return n
def T(s): return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
out = open(sys.argv[1], "w")
files = 0
for p in glob.glob(ROOT + "/*.jsonl") + glob.glob(ROOT + "/*/subagents/*.jsonl"):
    kind = "sub" if "/subagents/" in p else "lead"; pend = {}; files += 1
    first = None
    for l in open(p, errors="replace"):
        try: r = json.loads(l)
        except Exception: continue
        t = r.get("timestamp")
        if not t or t < WIN_START or t > WIN_END: continue
        if r.get("type") == "user" and first is None and kind == "lead":
            c = r.get("message", {}).get("content")
            if isinstance(c, str): first = c[:80]
            elif isinstance(c, list):
                for x in c:
                    if isinstance(x, dict) and x.get("type") == "text": first = x["text"][:80]; break
        if r.get("type") == "assistant":
            for c in r["message"].get("content") or []:
                if isinstance(c, dict) and c.get("type") == "tool_use" and c.get("name") == "Bash":
                    cmd = (c.get("input") or {}).get("command", "") or ""
                    if PAT.search(cmd):
                        pend[c["id"]] = (cmd, T(t), t, bool((c.get("input") or {}).get("run_in_background")))
        elif r.get("type") == "user":
            c = r.get("message", {}).get("content")
            if isinstance(c, list):
                for x in c:
                    if isinstance(x, dict) and x.get("type") == "tool_result" and x.get("tool_use_id") in pend:
                        cmd, t0, ts, bg = pend.pop(x["tool_use_id"])
                        out.write(json.dumps({"kind": kind, "file": p.replace(ROOT, ""), "ts": ts, "sprint": sprint_of(ts),
                                              "lat": round(T(t) - t0, 2), "err": bool(x.get("is_error")), "bg": bg,
                                              "cmd": cmd[:500], "first": first}) + "\n")
print("files", files)
