import pickle, collections, re
calls, ivs, res, comps, flows, order = pickle.load(open("lib2.pkl", "rb"))
t = collections.defaultdict(float); mdl = collections.defaultdict(float)
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if mid is not None and d <= 300:
        t[mid] += d
FAM = re.compile(r"([\w.-]+\.sh|git (?:push|fetch|merge|pull|rebase|commit|log|diff|status|worktree|add|show|checkout|branch|rev-parse|ls-remote|reset|cherry-pick|stash)|gh \w+( \w+)?|sleep|until|python3? [\w./-]+|python3? -I? ?-?|grep|rg|ls|cat|sed|awk|find|head|tail|wc|jq|echo|test|mkdir|cp|mv|rm|date|ps|kill|lsof|npm \w+|pytest|npx \w+|curl)")
def fam(cmd):
    c = cmd.strip()
    while True:
        m = re.match(r"cd [^\n;&|]+?(?:&&|;|\n)\s*", c)
        if not m: break
        c = c[m.end():]
    m = re.match(r"(?:[A-Za-z_]\w*=\S*\s+)+", c)
    if m and not re.match(r"[A-Za-z_]\w*=\$\(", c[m.end():] or "x"): c = c[m.end():]
    m = FAM.search(c)
    return re.sub(r"^.*/", "", m.group(1)) if m else (c.split() or ["?"])[0][:20]
SP = (325, 326)
F = {s: collections.defaultdict(lambda: [0, 0.0]) for s in SP}
seqs = {s: collections.Counter() for s in SP}
by_u = collections.defaultdict(list)
for mi, c in calls.items():
    if c["s"] in SP:
        by_u[(c["s"], c["u"])].append((c["i"], mi))
for (s, u), l in by_u.items():
    l.sort(); prev = None
    for i, mi in l:
        c = calls[mi]; tus = [b for b in c["b"] if b[0] == "tu"]
        if not tus: k = "text"
        elif tus[0][1] == "Bash": k = fam(tus[0][3])
        else: k = tus[0][1].replace("mcp__plugin_context-mode_context-mode__", "")
        x = F[s][k]; x[0] += 1; x[1] += t[mi]
        if prev: seqs[s][(prev, k)] += 1
        prev = k
for s in SP:
    print("== s%d Bash/tool families (all classes) calls, call-active h" % s)
    for k, v in sorted(F[s].items(), key=lambda kv: -kv[1][0])[:30]: print("   %-30s %5d %.2f h" % (k, v[0], v[1] / 3600))
    print("== s%d most frequent consecutive pairs" % s)
    for k, v in seqs[s].most_common(18): print("   %5d  %s -> %s" % (v, k[0], k[1]))
