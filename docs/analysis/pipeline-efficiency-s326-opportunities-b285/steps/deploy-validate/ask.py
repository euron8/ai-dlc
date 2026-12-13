import json, sys, glob, os
src = glob.glob(os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/666051b8*.jsonl"))[0]
want = sys.argv[1]
for l in open(src):
    if "AskUserQuestion" not in l and "Your questions have been answered" not in l:
        continue
    d = json.loads(l)
    if not d.get("timestamp", "").startswith(want):
        continue
    for b in (d.get("message") or {}).get("content", []):
        if isinstance(b, dict):
            if b.get("type") == "tool_use":
                print(json.dumps(b["input"], indent=1)[:2500])
            elif b.get("type") == "tool_result":
                print("RES", str(b.get("content"))[:600])
