import pickle, re, collections, datetime, statistics as S, random
C, ids, inp, out, T = pickle.load(open("s327.pkl", "rb"))
calls, ivs, res, comps, flows, order = pickle.load(open("lib.pkl", "rb"))
T2 = collections.defaultdict(float)
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if mid and d <= 300: T2[mid] += d
RD = re.compile(r"(^|[;&|\n]\s*)(grep|sed|awk|head|cat|tail|rg)\b[^;&|\n]*(scripts/ai-dlc/|\.claude/hooks/)")
HP = re.compile(r"scripts/ai-dlc/[\w.-]+\.sh[^\n;|&]* (--help|-h)\b")
def engine(name, summ):
    return bool(HP.search(summ) or (name == "Read" and re.search(r"/scripts/ai-dlc/|/\.claude/hooks/", summ)) or (name == "Bash" and RD.search(summ)))
print("== engine source/help, tightened (lib summaries, cut at 900 chars)")
for sp in (324, 325, 326, 327):
    ms = set(); k = collections.Counter()
    for m, c in calls.items():
        if c["s"] != sp: continue
        for b in c["b"]:
            if b[0] == "tu" and engine(b[1], b[3]):
                ms.add(m); k["help" if HP.search(b[3]) else "read" if b[1] == "Read" else "shell"] += 1
    n = sum(1 for c in calls.values() if c["s"] == sp)
    print(sp, "msgs", len(ms), "of", n, "%.1f%%" % (100 * len(ms) / n), "h %.2f" % (sum(T2[m] for m in ms) / 3600), dict(k))
q = [i for i in inp if engine(inp[i][0], str(inp[i][1].get("command") or inp[i][1].get("file_path") or ""))]
random.seed(1)
for i in random.sample(q, 10): print("   S", inp[i][0], re.sub(r"\s+", " ", str(inp[i][1].get("command") or inp[i][1].get("file_path")))[:110])
# context growth with full results
rb = collections.Counter()
for i, m in ids.items():
    if i in out: rb[m] += len(out[i][0].encode())
for model in ("qwen38flash-m5max",):
    rows = []
    for u, mids in order.items():
        for a, b in zip(mids, mids[1:]):
            A, B = calls[a], calls[b]
            if A["s"] != 327 or A["model"] != model or B["model"] != model: continue
            d = sum(B["uu"][:3]) - sum(A["uu"][:3])
            if d < 0 or d > 60000: continue
            rows.append((d, sum(x[1] for x in A["b"] if x[0] == "th"), rb[a], sum(len(x[3]) for x in A["b"] if x[0] == "tu") + sum(x[1] for x in A["b"] if x[0] == "tx")))
    X = [[1, r[1], r[2], r[3]] for r in rows]; y = [r[0] for r in rows]; n = 4
    M = [[sum(x[i] * x[j] for x in X) for j in range(n)] + [sum(x[i] * v for x, v in zip(X, y))] for i in range(n)]
    for i in range(n):
        for k in range(i + 1, n):
            f = M[k][i] / M[i][i]; M[k] = [a - f * b for a, b in zip(M[k], M[i])]
    c = [0] * n
    for i in reversed(range(n)): c[i] = (M[i][n] - sum(M[i][j] * c[j] for j in range(i + 1, n))) / M[i][i]
    tot = sum(y)
    print("growth", model, len(rows), tot, "coef", [round(v, 3) for v in c], "thinking %.2f results %.2f" % (c[1] * sum(r[1] for r in rows) / tot, c[2] * sum(r[2] for r in rows) / tot))
# hook bound from trivial calls
ep = lambda s: datetime.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
def trivial(i):
    n, a = inp[i][0], inp[i][1]; c = a.get("command", "")
    if n == "Bash": return bool(re.match(r"\s*(rm -f \S*pipeline-paused\.flag|date\b[^;&|\n]*|ls [^;&|\n]*)\s*$", c))
    if n == "Read": return bool(a.get("limit"))
    return False
tv = [ep(out[i][2]) - ep(inp[i][3]) for i in inp if trivial(i) and not out[i][1]]
tv.sort()
print("trivial calls", len(tv), "median s %.3f p90 %.3f" % (S.median(tv), tv[int(len(tv) * .9)]), "median x all tool_use = %.2f h" % (S.median(tv) * len(inp) / 3600))
print("trivial 14-18s", sum(1 for v in tv if 14 <= v <= 18), ">=280s", sum(1 for v in tv if v >= 280))
print("all non-ask tool calls 14-18s", sum(1 for i in inp if inp[i][0] != "AskUserQuestion" and 14 <= ep(out[i][2]) - ep(inp[i][3]) <= 18), "280-330s", sum(1 for i in inp if inp[i][0] != "AskUserQuestion" and 280 <= ep(out[i][2]) - ep(inp[i][3]) <= 330))
# model hours by folded class
CL, span, ref, bym = pickle.load(open("cls.pkl", "rb"))
def fold(m):
    k = CL[m]
    if k.startswith("t "):
        k = next((v for v in sorted(set(CL.values())) if v.startswith(k[-2] + " ")), "t")
    return k
g = collections.defaultdict(lambda: [0, 0.0, 0.0, 0.0])
for m in C:
    a = g[fold(m)]; a[0] += 1
    for j in range(3): a[j + 1] += T.get(m, [0, 0, 0])[j] / 3600
print("class calls model tool harness", {k: (v[0], round(v[1], 2), round(v[2], 2), round(v[3], 2)) for k, v in sorted(g.items(), key=lambda kv: -kv[1][1])})
print("sum", [round(sum(v[j] for v in g.values()), 2) for j in (1, 2, 3)])
