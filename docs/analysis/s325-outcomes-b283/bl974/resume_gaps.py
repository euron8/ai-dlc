"""For named resumed agents: last record timestamp before the resume and the first after, the gap (resumes.py counts a
resume only when the gap exceeds 300 s), the agent's description from its meta file, and its marks/--mark-repair."""
import glob, json, os, sys
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
for ag, tres in (("a1b1ffedbee3201dd", "2026-12-01T22:29:00.707Z"), ("ad4f9ebcc42af2e78", "2026-12-02T21:57:00.910Z"), ("aff9ba0a74e5fcfeb", "2026-12-02T21:57:23.983Z")):
    p = glob.glob(ROOT + "/*/subagents/agent-%s.jsonl" % ag)[0]
    meta = p[:-6] + ".meta.json"; desc = json.load(open(meta)).get("description", "") if os.path.exists(meta) else ""
    before = after = None
    for l in open(p, errors="replace"):
        try: t = json.loads(l).get("timestamp")
        except Exception: continue
        if not t: continue
        if t < tres: before = t
        elif after is None: after = t
    import datetime as dt
    T = lambda s: dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
    print(ag, "| desc:", desc[:90], "| last before", before, "| first after", after, "| gap s %.0f" % (T(after) - T(before)))
