import pickle, collections
calls, ivs, res, comps, flows, order = pickle.load(open("lib2.pkl", "rb"))
D = collections.defaultdict(lambda: [0, 0.0])
prev = {}
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if s in (325, 326) and ty == "queue-operation" and sk == "harness" and d <= 300:
        pt = prev.get(u, ("?", ""))
        x = D[(s, det, pt[0], pt[1][:22])]; x[0] += 1; x[1] += d
    prev[u] = (ty, det)
for k, v in sorted(D.items(), key=lambda kv: -kv[1][1])[:10]: print(k, v[0], "%.2f h" % (v[1] / 3600))
