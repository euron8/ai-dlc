import pickle, collections, re, sys
calls, ivs, res, comps, flows, order = pickle.load(open("lib2.pkl", "rb"))
sp = int(sys.argv[1]); cl = sys.argv[2]; N = int(sys.argv[3]) if len(sys.argv) > 3 else 25
t = collections.defaultdict(float)
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if mid is not None and d <= 300: t[mid] += d
def norm(cmd):
    c = re.sub(r"\s+", " ", cmd)
    c = re.sub(r"/Users/n8/git/graph/", "G/", c)
    c = re.sub(r"[0-9a-f]{7,40}", "H", c)
    c = re.sub(r"\d{8}T\d{6}Z|\d{4}-\d\d-\d\d[T ]\d\d:\d\d:\d\dZ?", "TS", c)
    c = re.sub(r"story-\d+-\d+[\w.-]*|\b\d{3,}\b", "N", c)
    return c[:110]
A = collections.defaultdict(lambda: [0, 0.0])
for m, c in calls.items():
    if c["s"] != sp or c["cls"] != cl: continue
    tus = [b for b in c["b"] if b[0] == "tu"]
    if not tus: continue
    k = tus[0][1] + " " + (norm(tus[0][3]) if tus[0][1] == "Bash" else re.sub(r"[^/]*/", "", tus[0][3])[:60] if tus[0][1] in ("Read", "Edit", "Write") else "")
    A[k][0] += 1; A[k][1] += t[m]
for k, v in sorted(A.items(), key=lambda kv: -kv[1][1])[:N]:
    print("%4d %.2fh  %s" % (v[0], v[1] / 3600, k))
