import pickle, collections, bisect, statistics as S
calls, ivs, res, comps, flows, order = pickle.load(open("lib2.pkl", "rb"))
P = {'opus': 0.2, 'sonnet': 0.2}
bu = collections.defaultdict(list)
for m, c in calls.items(): bu[c["u"]].append((c["t0"], c["model"]))
for u in bu: bu[u].sort()
G = collections.defaultdict(list)
for c in comps:
    if c.get("cs") or c["s"] not in (325, 326): continue
    l = bu.get(c["u"], []); i = bisect.bisect_right([x[0] for x in l], c["f"]) - 1
    mdl = l[i][1] if i >= 0 else "?"
    g = "hosted" if mdl and mdl.startswith("claude") else "local"
    G[(c["s"], g)].append(c.get("preTokens") or 0)
for k in sorted(G): v = G[k]; print(k, "compactions", len(v), "preTokens median %d max %d" % (S.median(v), max(v)))
nc = collections.Counter()
for c in calls.values():
    if c["s"] in (325, 326): nc[(c["s"], "hosted" if (c["model"] or "").startswith("claude") else "local")] += 1
print("calls per group", dict(nc))
# $ of context above thresholds, s326 hosted calls
for th in (150000, 200000, 250000):
    x = 0.0; n = 0
    for c in calls.values():
        if c["s"] == 326 and (c["model"] or "").startswith("claude"):
            ctx = c["uu"][0] + c["uu"][1] + c["uu"][2]
            if ctx > th: x += (ctx - th) * 0.2 / 1e6; n += 1
    print("s326 hosted: cache-read $ for context above %dk: $%.1f over %d calls" % (th // 1000, x, n))
