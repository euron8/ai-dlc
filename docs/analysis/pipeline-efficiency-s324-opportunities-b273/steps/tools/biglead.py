"""Lead gaps over 300 s that are not an operator wait (extract.py's agent_wait rule: gap not closed by a human prompt).
For each: open call before the gap, closing record kind, step (lead seg containing it), the roles of spawns alive in it."""
import collections, datetime as dt, glob, json, os, sys
OUT = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/"
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
def T(s): return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
sp = [json.loads(l) for l in open(OUT + "spawns.jsonl")]
sp = [(T(x["start"]), T(x["end"]), x["role"], x["step"], x["sprint"], x["description"] or "") for x in sp if x.get("start") and x.get("end")]
segs = [json.loads(l) for l in open(OUT + "segs.jsonl")]
segs = [(T(s["first"]), T(s["last"]), s["step"]) for s in segs if s["kind"] == "lead" and s["sprint"] == 324 and s.get("first")]
def step_at(t):
    for a, b, s in segs:
        if a <= t <= b: return s
    return "?"
rows = []
WS, WE = T("2026-11-20T04:17:36Z"), T("2026-11-29T21:59:58Z")
for p in glob.glob(ROOT + "/*.jsonl"):
    prev = None; pk = ""
    for l in open(p, errors="replace"):
        if '"timestamp"' not in l: continue
        try: r = json.loads(l)
        except Exception: continue
        ts = r.get("timestamp")
        if not ts: continue
        t = T(ts)
        if t < WS or t > WE: prev = None; continue
        c = (r.get("message") or {}).get("content")
        typ = r.get("type")
        if prev is not None and t - prev > 300:
            human = False
            if typ == "user":
                if isinstance(c, str): human = not c.startswith("<task-notification") and "<system-reminder" not in c[:50]
                elif isinstance(c, list) and c and all(isinstance(x, dict) and x.get("type") == "text" for x in c):
                    tx = " ".join(x.get("text", "") for x in c)
                    human = not tx.lstrip().startswith("<task-notification")
            if not human and not pk.startswith("AskUserQuestion"):
                alive = collections.Counter(s[2] for s in sp if s[0] <= prev + 60 and s[1] >= t - 60)
                rows.append((t - prev, prev, t, pk, typ, step_at(prev), alive, os.path.basename(p)[:8]))
        prev = t
        if isinstance(c, list):
            for b in c:
                if isinstance(b, dict) and b.get("type") == "tool_use":
                    pk = b["name"] + " " + str((b.get("input") or {}).get("command") or (b.get("input") or {}).get("description") or "")[:70].replace("\n", " ")
                elif isinstance(b, dict) and b.get("type") == "text" and typ == "assistant": pk = "text:" + b["text"][:60].replace("\n", " ")
rows.sort(reverse=True)
tot = sum(r[0] for r in rows)
print("lead non-operator gaps >300 s:", len(rows), f"total {tot/3600:.2f} h")
by = collections.defaultdict(lambda: [0, 0.0])
for r in rows:
    k = r[3].split(" ")[0][:28]
    by[k][0] += 1; by[k][1] += r[0]
print("by open tool:", {k: (v[0], round(v[1] / 3600, 2)) for k, v in sorted(by.items(), key=lambda kv: -kv[1][1])[:8]})
by = collections.defaultdict(lambda: [0, 0.0])
for r in rows: by[r[5]][0] += 1; by[r[5]][1] += r[0]
print("by step:", {k: (v[0], round(v[1] / 3600, 2)) for k, v in sorted(by.items(), key=lambda kv: -kv[1][1])[:10]})
by = collections.defaultdict(float)
for r in rows:
    if r[6]:
        top = r[6].most_common(1)[0][0]
        by[top] += r[0]
    else: by["(no subagent alive)"] += r[0]
print("by role alive (most numerous):", {k: round(v / 3600, 2) for k, v in sorted(by.items(), key=lambda kv: -kv[1])[:10]})
print("--- top 25")
for g, a, b, pk, typ, st, alive, sid in rows[:25]:
    print(f"{g/60:6.0f}m {dt.datetime.utcfromtimestamp(a):%m-%d %H:%M} step={st[:24]:24} open={pk[:60]:60} alive={dict(alive.most_common(3))}")
