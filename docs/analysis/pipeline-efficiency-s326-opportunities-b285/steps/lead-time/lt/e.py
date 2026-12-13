import pickle, collections, statistics as S, datetime as dt
calls, ivs, res, comps, flows, order = pickle.load(open("lib2.pkl", "rb"))
t = collections.defaultdict(lambda: [0.0, 0.0])
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if mid is not None and d <= 300:
        t[mid][0] += d
        if sk == "model": t[mid][1] += d
def mg(m):
    return "hosted" if m and m.startswith("claude") else "local" if m and not m.startswith("<") else None
def iso(f): return dt.datetime.fromtimestamp(f, dt.UTC).strftime("%m-%d %H:%M")
# runs within session 822ff83c: consecutive same group
for pref in ("822ff83c", "45a68cea"):
    cs = sorted([(c["t0"], m, c) for m, c in calls.items() if c["u"].startswith(pref) and c["s"] == 326])
    runs = []
    for t0, m, c in cs:
        g = mg(c["model"])
        if g is None: continue
        if runs and runs[-1][0] == g: runs[-1][1].append(m)
        else: runs.append([g, [m]])
    for g, ms in runs:
        if len(ms) < 40: continue
        c0 = calls[ms[0]]; c1 = calls[ms[-1]]
        steps = collections.Counter(calls[m]["step"].split("[")[0] for m in ms)
        out = sum(calls[m]["uu"][3] for m in ms); mh = sum(t[m][1] for m in ms)
        print(pref, g, iso(c0["t0"]), iso(c1["t0"]), "n", len(ms), "model h %.2f s/call %.1f out/call %d s/1k %.2f ctx %dk" % (mh / 3600, mh / len(ms), out / len(ms), mh / out * 1000, S.mean(sum(calls[m]["uu"][:3]) for m in ms) / 1000), dict(steps.most_common(3)))
# counterfactual: fit per group, apply to the other group's calls
def fit(pts):
    n = len(pts); mx = sum(x for x, y in pts) / n; my = sum(y for x, y in pts) / n
    b = sum((x - mx) * (y - my) for x, y in pts) / sum((x - mx) ** 2 for x, y in pts)
    return my - b * mx, b
def pts(sp, grp, model_pref=None):
    return [(c["uu"][3], t[m][1]) for m, c in calls.items() if c["s"] == sp and mg(c["model"]) == grp and 0 < t[m][1] <= 300 and (model_pref is None or c["model"].startswith(model_pref))]
H = pts(326, "hosted"); L = pts(326, "local"); L5 = pts(325, "local")
aH = fit(H); aL = fit(L); aL5 = fit(L5)
print("fits hosted s326 a=%.2f b=%.2f s/1k | local s326 a=%.2f b=%.2f | local s325 a=%.2f b=%.2f" % (aH[0], aH[1] * 1000, aL[0], aL[1] * 1000, aL5[0], aL5[1] * 1000))
act = sum(y for x, y in H); cfl = sum(aL[0] + aL[1] * x for x, y in H); cfl5 = sum(aL5[0] + aL5[1] * x for x, y in H)
print("s326 hosted calls n=%d actual %.2f h ; same calls at s326-local fit %.2f h ; at s325-local fit %.2f h" % (len(H), act / 3600, cfl / 3600, cfl5 / 3600))
act5 = sum(y for x, y in L5); cfh = sum(aH[0] + aH[1] * x for x, y in L5)
print("s325 local calls n=%d actual %.2f h ; same calls at s326-hosted fit %.2f h" % (len(L5), act5 / 3600, cfh / 3600))
act6 = sum(y for x, y in L); cfh6 = sum(aH[0] + aH[1] * x for x, y in L)
print("s326 local calls n=%d actual %.2f h ; same calls at hosted fit %.2f h" % (len(L), act6 / 3600, cfh6 / 3600))
# hosted per-call fixed latency check: calls with output < 60 tokens
for nm, P in (("hosted s326", H), ("local s326", L), ("local s325", L5)):
    sm = [y for x, y in P if x < 60]; print(nm, "calls with out<60 tok: n %d median %.1fs mean %.1fs" % (len(sm), S.median(sm), S.mean(sm)))
# opus vs sonnet by out<60
for pref in ("claude-opus", "claude-sonnet"):
    P = pts(326, "hosted", pref); sm = [y for x, y in P if x < 60]
    print(pref, "n", len(P), "short calls n %d median %.1fs" % (len(sm), S.median(sm)), "fit a=%.2f b=%.2f s/1k" % (fit(P)[0], fit(P)[1] * 1000))
