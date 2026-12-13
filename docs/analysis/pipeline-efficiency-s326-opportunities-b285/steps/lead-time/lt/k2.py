import pickle
calls, ivs, res, comps, flows, order = pickle.load(open("lib2.pkl", "rb"))
P = {'opus': (4, 20, 0.2, 8), 'sonnet': (2, 10, 0.2, 4)}
a = [0, 0, 0, 0]; n = 0; bad = 0
for c in calls.values():
    if c["s"] != 326: continue
    m = "opus" if "opus" in (c["model"] or "") else "sonnet" if "sonnet" in (c["model"] or "") else None
    if not m: continue
    pi, po, pcr, pcw = P[m]; i, cw, cr, o = c["uu"]
    a[0] += i * pi / 1e6; a[1] += cw * pcw / 1e6; a[2] += cr * pcr / 1e6; a[3] += o * po / 1e6; n += 1
print("s326 hosted $: input %.1f cache-write %.1f cache-read %.1f output %.1f total %.1f over %d calls" % (*a, sum(a), n))
