"""Adapted from steps/tools/build.py (s324 b273): per-call table for s324,s325,s326 using derived edges (out/edges.tsv).
Pairs tool_use with tool_result by id. Also writes admlines.jsonl (admission tokens). argv[1]=outdir."""
import datetime as dt, glob, json, os, re, sys
OUT = sys.argv[1]
SC = "/private/tmp/claude-501/s/585330788598/scratchpad/out"
EDG = []
for l in open(SC + "/edges.tsv"):
    p = l.rstrip("\n").split("\t")
    if p[0].isdigit(): EDG.append((p[1].replace("Z", "") if False else p[1], int(p[0])))
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
roles = {}
for l in open(SC + "/spawns.jsonl"):
    x = json.loads(l); roles[x["unit"]] = x
WIN_END = "2026-12-12T20:00:00Z"
def T(s): return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
ET = [(T(e), n) for e, n in EDG]
def sprint_of(t):
    x = T(t)
    for e, n in ET:
        if x < e: return n
TOK = re.compile(r"SUITE-ADMISSION|admission: |predicate: \d|headroom [\d.]+ GiB|step-?down|stepped down|QUEUED ticket|REFUSED", re.I)
out = open(OUT + "/calls.jsonl", "w"); adm = open(OUT + "/admlines.jsonl", "w")
for p in glob.glob(ROOT + "/*.jsonl") + glob.glob(ROOT + "/*/subagents/*.jsonl"):
    kind = "sub" if "/subagents/" in p else "lead"
    base = os.path.basename(p)[:-6]
    sess = os.path.basename(os.path.dirname(os.path.dirname(p))) if kind == "sub" else base
    pend = {}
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
                    if s not in (324, 325, 326): continue
                    i = c.get("input") or {}
                    cmd = i.get("command") or i.get("file_path") or i.get("description") or i.get("prompt", "")[:120] or json.dumps(i)[:200]
                    pend[c["id"]] = (c["name"], T(t), t, s, str(cmd)[:2500], bool(i.get("run_in_background")), i.get("timeout"))
        elif r.get("type") == "user":
            c = r.get("message", {}).get("content")
            if isinstance(c, list):
                for x in c:
                    if isinstance(x, dict) and x.get("type") == "tool_result" and x.get("tool_use_id") in pend:
                        name, t0, ts, s, cmd, bg, to = pend.pop(x["tool_use_id"])
                        cc = x.get("content")
                        txt = cc if isinstance(cc, str) else " ".join(y.get("text", "") for y in cc if isinstance(y, dict)) if isinstance(cc, list) else ""
                        sp = roles.get(base) or {}
                        rec = dict(kind=kind, sess=sess, unit=base, role=sp.get("role", "lead") if kind == "sub" else "lead",
                                   desc=(sp.get("description") or "") if kind == "sub" else "", sprint=s, tool=name, ts=ts, t0=t0,
                                   t1=T(r["timestamp"]), lat=round(T(r["timestamp"]) - t0, 2), err=bool(x.get("is_error")), cmd=cmd, bg=bg, to=to,
                                   rb=len(txt), head=txt[:300])
                        out.write(json.dumps(rec) + "\n")
                        if name != "Read" and TOK.search(txt):
                            lines = [ln[:300] for ln in txt.split("\n") if TOK.search(ln)][:40]
                            adm.write(json.dumps(dict(kind=kind, unit=base, sprint=s, tool=name, ts=ts, cmd=cmd[:300], err=rec["err"], lines=lines)) + "\n")
print("done")
