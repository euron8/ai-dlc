"""For each s324 join-refusal resume unit prefix given, print the executed Bash --mark / --check-shard / --check-part calls (tool_use paired with
tool_result by id) in that subagent transcript: time, command head, result head. usage: python3 -I marks974.py prefix [prefix...]"""
import glob, json, os, sys
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
for pre in sys.argv[1:]:
    ps = glob.glob(ROOT + "/*/subagents/" + pre + "*.jsonl")
    print("==", pre, len(ps), "file(s)")
    for p in ps:
        uses = {}
        for l in open(p, errors="replace"):
            if "wait-for-deliverable" not in l and "check-shard" not in l and "check-part" not in l and "tool_result" not in l: continue
            try: r = json.loads(l)
            except Exception: continue
            c = (r.get("message") or {}).get("content")
            if not isinstance(c, list): continue
            for x in c:
                if not isinstance(x, dict): continue
                if x.get("type") == "tool_use" and x.get("name") == "Bash":
                    cmd = (x.get("input") or {}).get("command", "")
                    if "--mark" in cmd or "--check-shard" in cmd or "--check-part" in cmd:
                        uses[x["id"]] = (r.get("timestamp"), cmd[:200].replace("\n", " "))
                elif x.get("type") == "tool_result" and x.get("tool_use_id") in uses:
                    u = uses.pop(x["tool_use_id"]); cc = x.get("content"); cc = cc if isinstance(cc, str) else json.dumps(cc)
                    print(" ", u[0], "|", u[1][:150], "| err" if x.get("is_error") else "|", cc[:200].replace("\n", " "))
