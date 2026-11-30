"""List every s324 join-refusal-class resume (resumes.py's own classifier and cut) with time, role, unit, spawn row fields and message head.
usage: python3 -I list974.py OUT  (EXTRACT_WIN_END honoured). Output to stdout."""
import glob, json, os, sys, datetime as dt
sys.path.insert(0, "")
OUT = sys.argv[1]
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
WIN_END = os.environ.get("EXTRACT_WIN_END") or "2099"
def T(s): return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
def classify(c):
    c = c.lower()
    if "api connection error" in c or "api error" in c or "terminated" in c: return "api-error"
    if any(k in c for k in ("join refused", "refused your", "the join", "merge requires", "merge refused")): return "join-refusal"
    if "escalat" in c: return "escalation"
    if "gate" in c and ("fail" in c or "rework" in c): return "gate-rework"
    return "other"
own = {}
for l in open(OUT + "/spawns.jsonl"):
    r = json.loads(l); own[r["unit"]] = r
want = int(sys.argv[2]) if len(sys.argv) > 2 else 324
n = 0
for p in sorted(glob.glob(ROOT + "/*/subagents/*.jsonl")):
    u = os.path.basename(p)[:-6]
    if u not in own or own[u]["sprint"] != want: continue
    last = None
    for l in open(p, errors="replace"):
        try: r = json.loads(l)
        except Exception: continue
        t = r.get("timestamp")
        if not t or t > WIN_END: continue
        now = T(t)
        if last and now - last > 300 and r.get("type") == "user":
            c = (r.get("message") or {}).get("content")
            if not (isinstance(c, list) and any(isinstance(x, dict) and x.get("type") == "tool_result" for x in c)):
                txt = c if isinstance(c, str) else json.dumps(c)
                if classify(txt) == "join-refusal":
                    n += 1
                    o = own[u]
                    print(f"#{n} {t} idle {(now-last)/60:.0f}min unit={u[:10]} role={o.get('role')} step={o.get('step')} keys={sorted(o.keys())[:12]}")
                    print("   MSG:", txt[:420].replace("\n", " "))
        last = now
print("count", n)
