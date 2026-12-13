import pickle, collections, re, sys
sys.path.insert(0, ".")
exec(open("g.py").read().split("SP = (325, 326)")[0].replace("t[mid] += d", "t[mid] += d; tl[mid] += d if sk.startswith('tool:') else 0").replace("t = collections.defaultdict(float);", "t = collections.defaultdict(float); tl = collections.defaultdict(float);"))
for s in (325, 326):
    F = collections.defaultdict(lambda: [0, 0.0]); tot = 0.0
    for mi, c in calls.items():
        if c["s"] != s: continue
        tus = [b for b in c["b"] if b[0] == "tu"]
        if not tus or tus[0][1] in ("AskUserQuestion", "Yield"): continue
        k = fam(tus[0][3]) if tus[0][1] == "Bash" else tus[0][1].replace("mcp__plugin_context-mode_context-mode__", "ctx_")
        F[k][0] += 1; F[k][1] += tl[mi]; tot += tl[mi]
    print("== s%d tool-execution seconds by family (excl AskUserQuestion, Yield); total %.2f h" % (s, tot / 3600))
    for k, v in sorted(F.items(), key=lambda kv: -kv[1][1])[:12]: print("   %-30s %5d calls %.2f h  %.1f s each" % (k, v[0], v[1] / 3600, v[1] / v[0]))
