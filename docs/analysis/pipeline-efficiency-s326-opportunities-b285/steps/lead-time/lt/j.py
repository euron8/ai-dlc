import pickle, collections
calls, ivs, res, comps, flows, order = pickle.load(open("lib2.pkl", "rb"))
H = collections.defaultdict(lambda: collections.defaultdict(lambda: [0, 0.0]))
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if s in (325, 326) and sk == "harness" and d <= 300:
        x = H[s][(ty, det[:40])]; x[0] += 1; x[1] += d
for s in (325, 326):
    print("== s%d harness total %.2f h" % (s, sum(v[1] for v in H[s].values()) / 3600))
    for k, v in sorted(H[s].items(), key=lambda kv: -kv[1][1])[:10]: print("  %-50s %6d %.2f h %.1f s each" % (k, v[0], v[1] / 3600, v[1] / v[0]))
