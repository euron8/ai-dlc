"""Print the lead's grep result (toolu_IiMAe1Nk5Tqz5A-4nhHgvz5K), the SendMessage to the fan-in writer, the writer
a1b1ffedbee3201dd's Edits carrying 'source: n/a', and any Write by a1b1ff of the serial record."""
import glob, json, os
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
IDS = {"toolu_IiMAe1Nk5Tqz5A-4nhHgvz5K", "toolu_XzjhtN2z1UxIeY2_8Hy5vXaw", "toolu_01FtFhZpGLv9RNM5NiTNr5a9", "toolu_01X6K3EX9xbSAWy5HEqHBQ9g"}
files = [ROOT + "/21a8328e-583f-45ed-84a9-3e941285efcc.jsonl"] + glob.glob(ROOT + "/*/subagents/agent-a1b1ffedbee3201dd.jsonl")
for p in files:
    for l in open(p, errors="replace"):
        try: r = json.loads(l)
        except Exception: continue
        c = (r.get("message") or {}).get("content")
        if not isinstance(c, list): continue
        for x in c:
            if not isinstance(x, dict): continue
            if x.get("type") == "tool_use" and (x.get("id") in IDS or (x.get("name") == "Write" and "serial-repair-p1.md" in json.dumps(x.get("input")))):
                print("USE", r.get("timestamp"), os.path.basename(p)[:24], x.get("name"), json.dumps(x.get("input"))[:1500]); print()
            if x.get("type") == "tool_result" and x.get("tool_use_id") in IDS:
                cc = x.get("content"); cc = cc if isinstance(cc, str) else json.dumps(cc)
                print("RES", r.get("timestamp"), cc[:1500]); print()
