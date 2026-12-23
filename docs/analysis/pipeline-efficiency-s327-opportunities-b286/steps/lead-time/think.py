import os, pickle, collections, statistics as S
D = os.path.dirname(os.path.abspath(__file__))
calls, ivs, res, comps, flows, order = pickle.load(open(D + "/lib.pkl", "rb"))
T = collections.defaultdict(float)
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if mid and sk == "model" and d <= 300: T[mid] += d
for sp in (324, 325, 326, 327):
    g = collections.defaultdict(collections.Counter)
    for m, c in calls.items():
        if c["s"] != sp: continue
        for b in c["b"]:
            if b[0] in ("th", "tx"): g[c["model"]][b[0]] += b[1]
        g[c["model"]]["out"] += c["uu"][3]; g[c["model"]]["n"] += 1
    for k, v in g.items():
        if v["n"] > 200: print(sp, k, "n", v["n"], "thinking chars/call %d text %d out tok %d" % (v["th"] / v["n"], v["tx"] / v["n"], v["out"] / v["n"]))
print("s327 median model s by out-token bucket (all models)")
b = collections.defaultdict(list)
for m, c in calls.items():
    if c["s"] == 327 and T.get(m, 0) > 0:
        o = c["uu"][3]
        k = next(k for k in (100, 250, 500, 1000, 2000, 4000, 10**9) if o <= k)
        b[k].append((T[m], o))
for k in sorted(b):
    v = b[k]
    print(" <=%d n %d med s %.1f sum h %.2f med tok %d share_tok %.2fM" % (k, len(v), S.median(x[0] for x in v), sum(x[0] for x in v) / 3600, S.median(x[1] for x in v), sum(x[1] for x in v) / 1e6))
print("by uncached input")
b = collections.defaultdict(list)
for m, c in calls.items():
    if c["s"] == 327 and T.get(m, 0) > 0:
        u = c["uu"][0] + c["uu"][1]
        k = next(k for k in (500, 2000, 10000, 50000, 10**9) if u <= k)
        b[k].append((T[m], u, c["uu"][3], c["uu"][2]))
for k in sorted(b):
    v = b[k]
    print(" uncached<=%d n %d med s %.1f mean %.1f sum h %.2f med out %d med cached %d" % (k, len(v), S.median(x[0] for x in v), sum(x[0] for x in v)/len(v), sum(x[0] for x in v) / 3600, S.median(x[2] for x in v), S.median(x[3] for x in v)))
