import os, pickle, collections, statistics as S
D = os.path.dirname(os.path.abspath(__file__))
C, ids, inp, out, T = pickle.load(open(D + "/s327.pkl", "rb"))
ss = collections.defaultdict(set)
for i, v in inp.items(): ss[ids[i]].add(v[2])
def rep(name, sel):
    x = [(c["uu"], T.get(m, [0, 0, 0])[0]) for m, c in C.items() if sel(m, c)]
    if not x: return
    y = [(u, t) for u, t in x if t > 0]
    n = len(y); X = [u[3] for u, t in y]; Y = [t for u, t in y]
    mx = sum(X) / n; my = sum(Y) / n
    b = sum((a - mx) * (c - my) for a, c in zip(X, Y)) / sum((a - mx) ** 2 for a in X)
    ctx = [sum(u[:3]) for u, t in x]
    print("%-24s calls %5d model h %.2f ctx med %d mean %d in/write/read(M) %.1f/%.1f/%.1f out mean %d med %d | s med %.1f mean %.1f p90 %.1f | tok/s %.0f | fit %.2fs + %.2f s/1k" % (
        name, len(x), sum(Y) / 3600, S.median(ctx), sum(ctx) / len(ctx), sum(u[0] for u, t in x) / 1e6, sum(u[1] for u, t in x) / 1e6, sum(u[2] for u, t in x) / 1e6,
        mx, S.median(X), S.median(Y), my, sorted(Y)[int(n * .9)], sum(X) / max(sum(Y), 1), my - b * mx, b * 1000))
for md in ("qwen38flash-m5max", "deepseek41"):
    rep(md, lambda m, c: c["model"] == md)
    for s in sorted(set(x for v in ss.values() for x in v)):
        rep("  " + md[:6] + " " + s, lambda m, c: c["model"] == md and s in ss[m])
# think share
th = collections.Counter(); tx = 0; tu = 0
for c in C.values():
    for b in c["b"]:
        if b[0] == "th": th["th"] += b[1]
        elif b[0] == "tx": th["tx"] += b[1]
        elif b[0] == "tu": th["tu"] += len(b[3])
print("chars thinking/text/tooluse-summary", dict(th))
print("decile of calls by model seconds, share of time:")
v = sorted((t[0] for t in T.values()), reverse=True); tot = sum(v)
for q in (.01, .1, .5): print(q, round(sum(v[:int(len(v) * q)]) / tot, 2))
