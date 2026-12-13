import json, re, collections, sys
D = sys.argv[1]
R = [json.loads(l) for l in open(D + "/calls.jsonl")]
def fam(c):
    c = c.strip()
    m = re.search(r"([\w.-]+\.sh)\b", c)
    if re.search(r"pytest", c): return "pytest"
    if m: return m.group(1)
    m = re.search(r"git (?:-C \S+ )?(push|fetch|merge|pull|rebase|commit|log|diff|status|worktree|add|checkout|show|branch|rev-parse|ls-remote|stash|cherry-pick|reset)", c)
    if m: return "git " + m.group(1)
    m = re.search(r"(npm (?:run )?\w+|npx \w+|python3? -m \w+|python3?|sleep|until|while|for|gh \w+ ?\w*|ruff|uv \w+|cargo \w+|ls|cat|grep|rg|sed|head|tail|find|jq|wc|echo|mkdir|cd|bash|curl|awk|date|test)\b", c)
    return m.group(1) if m else (c.split()[0][:30] if c.split() else "?")
for S in (324, 325, 326):
    for kind in ("lead", "sub"):
        sel = [r for r in R if r["sprint"] == S and r["kind"] == kind]
        B = [r for r in sel if r["tool"] == "Bash"]
        a = collections.defaultdict(lambda: [0, 0.0])
        for r in B:
            x = a[fam(r["cmd"])]; x[0] += 1; x[1] += r["lat"]
        tot = sum(v[1] for v in a.values())
        print(f"== s{S} {kind}: Bash calls {len(B)} total {tot/3600:.2f} h ; all tools {len(sel)} calls {sum(r['lat'] for r in sel)/3600:.2f} h")
        for k, v in sorted(a.items(), key=lambda kv: -kv[1][1])[:20]:
            print(f"   {k[:34]:34} {v[0]:6d} {v[1]:9.0f}s {v[1]/v[0]:7.1f}s/call")
        t = collections.defaultdict(lambda: [0, 0.0, 0])
        for r in sel:
            x = t[r["tool"]]; x[0] += 1; x[1] += r["lat"]; x[2] += r["err"]
        print("   -- by tool: " + "; ".join(f"{k[:40]} {v[0]}x {v[1]:.0f}s err{v[2]}" for k, v in sorted(t.items(), key=lambda kv: -kv[1][1])[:14]))
