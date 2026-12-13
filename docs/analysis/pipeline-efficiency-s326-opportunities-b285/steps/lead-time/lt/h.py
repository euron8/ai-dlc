import pickle, collections, re
calls, ivs, res, comps, flows, order = pickle.load(open("lib2.pkl", "rb"))
t = collections.defaultdict(float)
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if mid is not None and d <= 300: t[mid] += d
SP = (325, 326)
R = {s: collections.defaultdict(lambda: [0, 0.0, 0]) for s in SP}
tot = {s: [0, 0.0, 0] for s in SP}
for tid, r in res.items():
    if r["name"] != "Read": continue
    mi = r["mid"]
    if mi not in calls: continue
    s = calls[mi]["s"]
    if s not in SP: continue
    p = r["summ"].split(" |")[0]
    p = re.sub(r"^/Users/n8/(git/graph[^/]*/|\.claude/)", "", p)
    p = re.sub(r"s\d{3}", "sNNN", p); p = re.sub(r"\d{8}T\d{6}Z", "TS", p)
    x = R[s][p]; x[0] += 1; x[1] += t[mi]; x[2] += r["b"]
    y = tot[s]; y[0] += 1; y[1] += t[mi]; y[2] += r["b"]
for s in SP:
    print("== s%d Read: %d calls %.2f h %.1f MB; top targets by calls" % (s, tot[s][0], tot[s][1] / 3600, tot[s][2] / 1e6))
    for k, v in sorted(R[s].items(), key=lambda kv: -kv[1][0])[:16]: print("   %4d %.2fh %.2fMB  %s" % (v[0], v[1] / 3600, v[2] / 1e6, k[-75:]))
