import os, pickle, collections
D = os.path.dirname(os.path.abspath(__file__))
calls, ivs, res, comps, flows, order = pickle.load(open(D + "/lib.pkl", "rb"))
rb = collections.Counter()
for tid, r in res.items():
    if r["mid"]: rb[r["mid"]] += r["b"] or 0
for sp in (325, 327):
    for model in ("qwen38flash-m5max", "deepseek41"):
        rows = []
        for u, mids in order.items():
            for a, b in zip(mids, mids[1:]):
                A, B = calls[a], calls[b]
                if A["s"] != sp or A["model"] != model or B["model"] != model: continue
                d = sum(B["uu"][:3]) - sum(A["uu"][:3])
                if d < 0 or d > 60000: continue
                th = sum(x[1] for x in A["b"] if x[0] == "th"); tu = sum(len(x[3]) for x in A["b"] if x[0] == "tu"); tx = sum(x[1] for x in A["b"] if x[0] == "tx")
                rows.append((d, th, rb[a], tu + tx, A["uu"][3]))
        if len(rows) < 100: continue
        # least squares d = c0 + c1*th + c2*res + c3*(tu+tx)
        X = [[1, r[1], r[2], r[3]] for r in rows]; y = [r[0] for r in rows]
        n = 4
        M = [[sum(x[i] * x[j] for x in X) for j in range(n)] + [sum(x[i] * v for x, v in zip(X, y))] for i in range(n)]
        for i in range(n):
            for k in range(i + 1, n):
                f = M[k][i] / M[i][i]; M[k] = [a - f * b for a, b in zip(M[k], M[i])]
        c = [0] * n
        for i in reversed(range(n)): c[i] = (M[i][n] - sum(M[i][j] * c[j] for j in range(i + 1, n))) / M[i][i]
        tot = sum(y)
        print(sp, model, "pairs", len(rows), "ctx growth tok", tot, "coef base %.0f th/char %.3f res/byte %.3f own/char %.3f" % tuple(c),
              "share: thinking %.2f results %.2f other %.2f" % (c[1] * sum(r[1] for r in rows) / tot, c[2] * sum(r[2] for r in rows) / tot, 1 - (c[1] * sum(r[1] for r in rows) + c[2] * sum(r[2] for r in rows)) / tot))
