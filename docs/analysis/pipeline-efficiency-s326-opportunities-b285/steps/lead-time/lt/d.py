import pickle, collections, re
calls, ivs, res, comps, flows, order = pickle.load(open("lib2.pkl", "rb"))
t = collections.defaultdict(float)
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if mid is not None and d <= 300: t[mid] += d
SP = (323, 324, 325, 326)
N = {s: [0, 0.0, 0] for s in SP}
K = collections.defaultdict(lambda: collections.defaultdict(lambda: [0, 0.0]))
back = collections.Counter(); tot = collections.Counter()
for mi, c in calls.items():
    if c["s"] not in SP: continue
    for b in c["b"]:
        if b[0] == "tu" and b[1] == "Bash" and "snapshot-update.sh" in b[3]:
            n = N[c["s"]]; n[0] += 1; n[1] += t[mi]; n[2] += c["uu"][3]
            m = re.search(r"snapshot-update\.sh\s+(--[\w-]+)(?:\s+(\w+))?", b[3])
            k = m.group(1) + (" " + m.group(2) if m and m.group(1) == "--set" and m.group(2) else "") if m else "?"
            x = K[c["s"]][k]; x[0] += 1; x[1] += t[mi]
            break
for s in SP: print(s, "snapshot-update.sh calls %d, call-active %.2f h, out tok %d" % tuple(N[s]))
for s in (325, 326):
    print("-- s%d top option/key" % s)
    for k, v in sorted(K[s].items(), key=lambda kv: -kv[1][0])[:14]: print("   %-34s %4d %.2f h" % (k[:34], v[0], v[1] / 3600))
# consecutive snapshot calls: next call also snapshot-update
for s in (325, 326):
    seq = [(c["u"], c["i"], any(b[0] == "tu" and b[1] == "Bash" and "snapshot-update.sh" in b[3] for b in c["b"]), mi) for mi, c in calls.items() if c["s"] == s]
    seq.sort(key=lambda x: (x[0], x[1]))
    bb = 0; bbh = 0.0
    for a, b in zip(seq, seq[1:]):
        if a[0] == b[0] and a[2] and b[2]: bb += 1; bbh += t[b[3]]
    print("s%d back-to-back snapshot-update calls %d (second call active %.2f h)" % (s, bb, bbh / 3600))
