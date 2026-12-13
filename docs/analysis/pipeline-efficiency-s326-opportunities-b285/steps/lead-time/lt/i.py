import pickle, collections, re
calls, ivs, res, comps, flows, order = pickle.load(open("lib2.pkl", "rb"))
t = collections.defaultdict(lambda: [0.0, 0.0])
cl = collections.defaultdict(float)
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if d <= 300 and s in (323, 324, 325, 326): cl[(s, cls)] += d
    if mid is not None and d <= 300:
        t[mid][0] += d
        if sk == "model": t[mid][1] += d
print("== class active h from intervals (all sub-kinds, <=300 s)")
for c in sorted(set(k[1] for k in cl)):
    print("%-20s" % c, " ".join("s%d %.2f" % (s, cl[(s, c)] / 3600) for s in (323, 324, 325, 326)))
print("== skill/rule file Reads (ai-dlc skill tree), calls and call-active h")
S = {s: [0, 0.0, 0] for s in (323, 324, 325, 326)}
for tid, r in res.items():
    if r["name"] != "Read" or r["mid"] not in calls: continue
    c = calls[r["mid"]]
    if c["s"] in S and ".claude/skills/ai-dlc/" in r["summ"]:
        x = S[c["s"]]; x[0] += 1; x[1] += t[r["mid"]][0]; x[2] += r["b"]
for s, x in S.items(): print(s, "calls %d active %.2f h bytes %.1f MB" % (x[0], x[1] / 3600, x[2] / 1e6))
print("== matched steps (excl. planning and bug-investigation): s325 vs s326")
M = {"gate-validation", "implementation", "deploy-validate", "retro", "sprint-review", "handoff", "route", "route-fresh-start"}
for s in (325, 326):
    n = 0; mh = 0.0; th = 0.0
    for m, c in calls.items():
        if c["s"] == s and c["step"].split("[")[0] in M: n += 1; mh += t[m][1]; th += t[m][0]
    print(s, "calls %d model h %.2f call-active h %.2f; per story (10) calls %d model h %.2f" % (n, mh / 3600, th / 3600, n / 10, mh / 3600 / 10))
print("== planning steps in s325 (absent in s326)")
P = {"requirements", "architecture", "stories-test-strategy", "carry-over-evaluation"}
n = 0; mh = 0.0
for m, c in calls.items():
    if c["s"] == 325 and c["step"].split("[")[0] in P: n += 1; mh += t[m][1]
print("s325 planning calls %d model h %.2f" % (n, mh / 3600))
print("== s326 per model group: calls, model h, by hosted $ (leadmodel.csv): opus $161.02 sonnet $60.72")
