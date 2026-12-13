import pickle, collections, re
calls, ivs, res, comps, flows, order = pickle.load(open("lib2.pkl", "rb"))
SPS = (325, 326)
t = collections.defaultdict(float)
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if mid is not None and d <= 300: t[mid] += d
FAM = re.compile(r"([\w.-]+\.sh|git (?:push|fetch|merge|pull|rebase|commit|log|diff|status|worktree|add|show|checkout|branch|rev-parse|ls-remote|reset|cherry-pick|stash)|gh \w+( \w+)?|sleep|until|python3? [\w./-]+|grep|rg|ls|cat|sed|awk|find|head|tail|wc|jq|echo|test|cd|mkdir|cp|mv|rm|date|ps|kill|lsof|npm \w+|pytest|npx \w+|curl)")
def fam(cmd):
    c = re.sub(r"^(cd [^;&|]+(&&|;)\s*)", "", cmd.strip())
    m = FAM.search(c)
    return re.sub(r"^.*/", "", m.group(1)) if m else c.split()[0] if c.split() else "?"
A = collections.defaultdict(lambda: collections.defaultdict(lambda: [0, 0.0]))
for m, c in calls.items():
    if c["s"] not in SPS: continue
    tus = [b for b in c["b"] if b[0] == "tu"]
    if not tus: k = "(text-only)"
    elif tus[0][1] == "Bash": k = "Bash:" + fam(tus[0][3])
    else: k = tus[0][1].replace("mcp__plugin_context-mode_context-mode__", "")
    x = A[(c["s"], c["cls"])][k]; x[0] += 1; x[1] += t[m]
for key in sorted(A):
    if key[1] in ("merge", "snapshot", "other", "gate-run", "dispatch", "step-reread"):
        tot = sum(v[0] for v in A[key].values()); th = sum(v[1] for v in A[key].values()) / 3600
        print("==", key, "calls", tot, "%.2f h" % th)
        for k, v in sorted(A[key].items(), key=lambda kv: -kv[1][1])[:14]:
            print("   %-34s %5d %.2f h" % (k[:34], v[0], v[1] / 3600))
