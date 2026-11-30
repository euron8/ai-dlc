"""Per-call table for s323 and s324: every tool_use paired with its tool_result by id.
Fields: kind(lead/sub) sess unit role sprint tool t0 lat err cmd(input summary) rbytes adm(list of refusal lines) admtxt(first admission-ish line)
Output: calls.jsonl in the dir given as argv[1]. Window: sprints 323,324 by extract.py EDGES, pin EXTRACT_WIN_END."""
import ast, collections, datetime as dt, glob, json, os, re, sys
OUT = sys.argv[1]
EX = "/Users/n8/git/ai-dlc-wt-273-efficiency/docs/analysis/pipeline-efficiency-s317-s320/scripts/extract.py"
EDGES = next(ast.literal_eval(n.value) for n in ast.parse(open(EX).read()).body
             if isinstance(n, ast.Assign) and getattr(n.targets[0], "id", None) == "EDGES")
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
SP = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/spawns.jsonl"
roles = {}
for l in open(SP):
    x = json.loads(l); roles[x["unit"]] = (x["role"], x.get("step"), x.get("description"))
WIN_END = os.environ.get("EXTRACT_WIN_END", "2099")
def sprint_of(t):
    for e, n in EDGES:
        if t < e: return n
def T(s): return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
ADM = re.compile(r"[^\n]*(?:admission|REFUSED|headroom)[^\n]*", re.I)
out = open(OUT + "/calls.jsonl", "w")
files = 0
for p in glob.glob(ROOT + "/*.jsonl") + glob.glob(ROOT + "/*/subagents/*.jsonl"):
    kind = "sub" if "/subagents/" in p else "lead"
    base = os.path.basename(p)[:-6]
    sess = os.path.basename(os.path.dirname(os.path.dirname(p))) if kind == "sub" else base
    pend = {}
    files += 1
    for l in open(p, errors="replace"):
        if '"timestamp"' not in l: continue
        try: r = json.loads(l)
        except Exception: continue
        t = r.get("timestamp")
        if not t or t > WIN_END: continue
        if r.get("type") == "assistant":
            for c in r["message"].get("content") or []:
                if isinstance(c, dict) and c.get("type") == "tool_use":
                    s = sprint_of(t)
                    if s not in (323, 324): continue
                    i = c.get("input") or {}
                    cmd = i.get("command") or i.get("file_path") or i.get("description") or i.get("prompt", "")[:120] or json.dumps(i)[:200]
                    pend[c["id"]] = (c["name"], T(t), t, s, str(cmd)[:1500], i.get("offset"), i.get("limit"))
        elif r.get("type") == "user":
            c = r.get("message", {}).get("content")
            if isinstance(c, list):
                for x in c:
                    if isinstance(x, dict) and x.get("type") == "tool_result" and x.get("tool_use_id") in pend:
                        name, t0, ts, s, cmd, off, lim = pend.pop(x["tool_use_id"])
                        cc = x.get("content")
                        txt = cc if isinstance(cc, str) else " ".join(y.get("text", "") for y in cc if isinstance(y, dict)) if isinstance(cc, list) else ""
                        adm = [m.group(0)[:300] for m in ADM.finditer(txt)][:12] if ("dmission" in txt or "REFUSED" in txt) else []
                        rec = dict(kind=kind, sess=sess, unit=base, role=(roles.get(base) or ("lead", "", ""))[0] if kind == "sub" else "lead",
                                   desc=(roles.get(base) or ("", "", ""))[2] if kind == "sub" else "", sprint=s, tool=name, ts=ts, t0=t0,
                                   lat=round(T(r["timestamp"]) - t0, 2), err=bool(x.get("is_error")), cmd=cmd, off=off, lim=lim,
                                   rb=len(txt), head=txt[:200], adm=adm)
                        out.write(json.dumps(rec) + "\n")
print("files", files)
