"""Every executed per-part seal on paths ending with argv[1] (MARKED results, and --mark refusals), any agent.
usage: python3 -I marks_of.py s323/shards/requirements-elicitation-repair/06.md"""
import glob, json, os, re, sys
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
key = sys.argv[1]
for p in glob.glob(ROOT + "/*/subagents/agent-*.jsonl"):
    uses = {}
    for l in open(p, errors="replace"):
        if key not in l and "tool_result" not in l: continue
        try: r = json.loads(l)
        except Exception: continue
        c = (r.get("message") or {}).get("content")
        if not isinstance(c, list): continue
        for x in c:
            if not isinstance(x, dict): continue
            if x.get("type") == "tool_use" and x.get("name") == "Bash" and key in (x.get("input") or {}).get("command", "") and re.search(r"--mark|--check-part|--check-shard", x["input"]["command"]):
                uses[x["id"]] = r.get("timestamp")
            elif x.get("type") == "tool_result" and x.get("tool_use_id") in uses:
                cc = x.get("content"); cc = cc if isinstance(cc, str) else json.dumps(cc)
                print(uses.pop(x["tool_use_id"]), os.path.basename(p)[6:-6], "is_error=%s" % x.get("is_error"), cc[:200].replace("\n", " ; "))
