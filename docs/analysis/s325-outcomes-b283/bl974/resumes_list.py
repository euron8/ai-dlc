"""resumes.py's rules (docs/analysis/pipeline-efficiency-s317-s322/scripts/resumes.py: a gap over 300 s in a subagent
transcript closed by a user record with no tool_result; class by message text), printing each resume of the named
sprints with its agent, role, class, gap and message head. Control, same invocation: per-sprint join-refusal counts
must equal resumes.txt (s321 13, s323 4, s324 7, s325 0).
usage: EXTRACT_WIN_END=... python3 -I resumes_list.py <OUT> 325"""
import collections, datetime as dt, glob, json, os, sys
OUT = sys.argv[1]; LIST = {int(x) for x in sys.argv[2].split(",")}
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
    r = json.loads(l); own[r["unit"]] = (r["sprint"], r["role"])
n = collections.Counter()
for p in glob.glob(ROOT + "/*/subagents/*.jsonl"):
    u = os.path.basename(p)[:-6]
    if u not in own or own[u][0] not in (321, 323, 324, 325): continue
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
                txt = c if isinstance(c, str) else json.dumps(c); k = classify(txt); n[(own[u][0], k)] += 1
                if own[u][0] in LIST: print(t, u, own[u][1], k, "gap %.0f s" % (now - last), "|", txt[:200].replace("\n", " "))
        last = now
print("control join-refusal:", {s: n[(s, "join-refusal")] for s in (321, 323, 324, 325)})
