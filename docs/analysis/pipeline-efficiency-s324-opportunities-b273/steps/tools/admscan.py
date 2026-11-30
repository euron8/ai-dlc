"""Admission scan: every tool_result in s323/s324 whose text carries an admission token.
Keeps matching lines only (<=40 per result). Output admlines.jsonl: kind unit sprint tool ts cmd lines"""
import ast, datetime as dt, glob, json, os, re, sys
OUT = sys.argv[1]
EX = "/Users/n8/git/ai-dlc-wt-273-efficiency/docs/analysis/pipeline-efficiency-s317-s320/scripts/extract.py"
EDGES = next(ast.literal_eval(n.value) for n in ast.parse(open(EX).read()).body
             if isinstance(n, ast.Assign) and getattr(n.targets[0], "id", None) == "EDGES")
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
def sprint_of(t):
    for e, n in EDGES:
        if t < e: return n
TOK = re.compile(r"SUITE-ADMISSION|admission: |predicate: \d|headroom [\d.]+ GiB|step-?down|stepped down|stepping|-n [468] fits|QUEUED ticket", re.I)
out = open(OUT + "/admlines.jsonl", "w")
for p in glob.glob(ROOT + "/*.jsonl") + glob.glob(ROOT + "/*/subagents/*.jsonl"):
    kind = "sub" if "/subagents/" in p else "lead"; base = os.path.basename(p)[:-6]; pend = {}
    for l in open(p, errors="replace"):
        if '"timestamp"' not in l: continue
        if not ("dmission" in l or "headroom" in l or "tool_use" in l): continue
        try: r = json.loads(l)
        except Exception: continue
        t = r.get("timestamp")
        if not t or t > "2026-11-29T22:00:00Z": continue
        if r.get("type") == "assistant":
            for c in r["message"].get("content") or []:
                if isinstance(c, dict) and c.get("type") == "tool_use":
                    i = c.get("input") or {}
                    pend[c["id"]] = (c["name"], str(i.get("command") or i.get("file_path") or "")[:300])
        elif r.get("type") == "user":
            c = r.get("message", {}).get("content")
            if isinstance(c, list):
                for x in c:
                    if isinstance(x, dict) and x.get("type") == "tool_result":
                        cc = x.get("content")
                        txt = cc if isinstance(cc, str) else " ".join(y.get("text", "") for y in cc if isinstance(y, dict)) if isinstance(cc, list) else ""
                        nm, cmd = pend.get(x.get("tool_use_id"), ("?", ""))
                        s = sprint_of(t)
                        if s not in (323, 324): continue
                        lines = [ln[:300] for ln in txt.split("\n") if TOK.search(ln)][:40]
                        if lines:
                            out.write(json.dumps(dict(kind=kind, unit=base, sprint=s, tool=nm, ts=t, cmd=cmd, err=bool(x.get("is_error")), n=len(txt), lines=lines)) + "\n")
print("done")
