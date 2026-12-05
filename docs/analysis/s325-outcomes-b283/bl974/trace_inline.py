"""Saved forms of three inline traces (BL-974 s325 reading):
 A. fan-in remediator a1b1ffedbee3201dd: every Bash/Write/Edit from 22:15Z with result (the --mark-repair seal 22:24:47Z,
    the fix Edits 22:29Z) and the old/new of its Edits on the lane record;
 B. every tool_use in lead session 21a8328e and its subagents whose input carries '## Sweep' (who wrote the sweep entry);
 C. architecture lead bc951132 Bash calls 2026-12-02T21:40-21:58Z with results (the validate-gate-adjudication --merge
    refusal behind the two adjudicator resumes)."""
import glob, json, os
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
S21 = ROOT + "/21a8328e-583f-45ed-84a9-3e941285efcc"
def recs(p):
    for l in open(p, errors="replace"):
        try: yield json.loads(l)
        except Exception: pass
def content(r):
    c = (r.get("message") or {}).get("content"); return c if isinstance(c, list) else []
def res(x):
    cc = x.get("content"); return cc if isinstance(cc, str) else json.dumps(cc)
print("== A. a1b1ffedbee3201dd from 2026-12-01T22:15Z")
uses = {}
for r in recs(S21 + "/subagents/agent-a1b1ffedbee3201dd.jsonl"):
    t = r.get("timestamp") or ""
    for x in content(r):
        if not isinstance(x, dict): continue
        if x.get("type") == "tool_use" and x.get("name") in ("Bash", "Write", "Edit") and t >= "2026-12-01T22:15" and t < "2026-12-01T22:31":
            i = x["input"]; uses[x["id"]] = 1
            print(t, x["name"], i.get("file_path") or "", (i.get("command") or "")[:250].replace("\n", " ; "))
            if x["name"] == "Edit" and "serial-repair-p1.md" in (i.get("file_path") or ""):
                print("   OLD:", i.get("old_string", "")[:300].replace("\n", " / ")); print("   NEW:", i.get("new_string", "")[:300].replace("\n", " / "))
        elif x.get("type") == "tool_result" and x.get("tool_use_id") in uses:
            uses.pop(x["tool_use_id"]); print("   RES", res(x)[:200].replace("\n", " ; "))
print("== B. tool_use inputs carrying '## Sweep' in 21a8328e and its subagents")
for p in [S21 + ".jsonl"] + sorted(glob.glob(S21 + "/subagents/*.jsonl")):
    for r in recs(p):
        for x in content(r):
            if isinstance(x, dict) and x.get("type") == "tool_use" and "## Sweep" in json.dumps(x.get("input")):
                i = x["input"]; print(r.get("timestamp"), os.path.basename(p)[:28], x["name"], i.get("file_path") or (i.get("command") or "")[:150] or i.get("to"))
print("== C. bc951132 Bash 2026-12-02T21:40-21:58Z")
uses = {}
for r in recs(ROOT + "/bc951132-443c-4e23-a564-e02e3869687d.jsonl"):
    t = r.get("timestamp") or ""
    if not ("2026-12-02T21:40" <= t <= "2026-12-02T21:58"): continue
    for x in content(r):
        if not isinstance(x, dict): continue
        if x.get("type") == "tool_use" and x.get("name") == "Bash":
            uses[x["id"]] = 1; print(t, "CMD", x["input"]["command"][:220].replace("\n", " ; "))
        elif x.get("type") == "tool_result" and x.get("tool_use_id") in uses:
            uses.pop(x["tool_use_id"]); print("   RES", res(x)[:260].replace("\n", " ; "))
