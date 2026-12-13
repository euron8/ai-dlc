import pickle, collections, re
calls, ivs, res, comps, flows, order = pickle.load(open("lib2.pkl", "rb"))
P = {'opus': (4, 20, 0.2, 8), 'sonnet': (2, 10, 0.2, 4)}
t = collections.defaultdict(float)
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if mid is not None and d <= 300: t[mid] += d
def usd(c, pc=None):
    m = "opus" if "opus" in (c["model"] or "") else "sonnet" if "sonnet" in (c["model"] or "") else None
    if not m: return None
    pi, po, pcr, pcw = P[m]
    if pc == "5m": pcw = pi * 1.25
    i, cw, cr, o = c["uu"]
    return (i * pi + cw * pcw + cr * pcr + o * po) / 1e6
tot = 0.0; tot5 = 0.0; n = 0
C = collections.defaultdict(lambda: [0, 0.0, 0.0]); A = collections.defaultdict(lambda: [0, 0.0, 0.0]); St = collections.defaultdict(lambda: [0, 0.0, 0.0])
for m, c in calls.items():
    if c["s"] != 326: continue
    u = usd(c)
    if u is None: continue
    tot += u; tot5 += usd(c, "5m"); n += 1
    tus = [b for b in c["b"] if b[0] == "tu"]
    a = "text-only" if not tus else tus[0][1].replace("mcp__plugin_context-mode_context-mode__", "ctx_")
    for D, k in ((C, c["cls"]), (A, a), (St, c["step"].split("[")[0])):
        D[k][0] += 1; D[k][1] += u; D[k][2] += t[m]
print("s326 hosted calls %d, $ 1h-write %.1f, 5m-write %.1f (roll: lead 1h 221.7, 5m 202.3)" % (n, tot, tot5))
for nm, D in (("class", C), ("activity", A), ("step", St)):
    print("-- by", nm)
    for k, v in sorted(D.items(), key=lambda kv: -kv[1][1])[:11]: print("  %-24s calls %5d $%6.1f  call-active %.2f h  $/call %.3f" % (k, v[0], v[1], v[2] / 3600, v[1] / v[0]))
