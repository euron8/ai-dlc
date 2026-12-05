"""List s325 spawns whose first prompt names stories-p2/07.md, with how many distinct p2 shard paths each names."""
import glob, json, os, re
TR = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
S = "/private/tmp/claude-501/s/654607012075/scratchpad/ext325/out/spawns.jsonl"
rows = [json.loads(l) for l in open(S) if '"sprint": 325' in l or '"sprint": "325"' in l]
path_of = {os.path.basename(p)[:-6]: p for p in glob.glob(TR + "/*/subagents/*.jsonl")}
def fp(u):
    for l in open(path_of[u], errors="replace"):
        r = json.loads(l)
        if r.get("type") == "user":
            c = r["message"].get("content")
            return c if isinstance(c, str) else " ".join(x.get("text", "") for x in c if isinstance(x, dict))
    return ""
print("rows", len(rows))
for r in rows:
    if r["unit"] not in path_of: continue
    t = fp(r["unit"])
    for tok in ("stories-p2/07.md", "stories-p2/cross.md"):
        if tok in t:
            print(tok, r["unit"][:14], r["step"], r["model_ran"], r["usd"], r["minutes"], r["tok"], r["description"],
                  "distinct p2 paths named:", len(set(re.findall(r"stories-p2/(\d\d|cross)\.md", t))))
