import os, json, glob, pickle, collections, re
D = os.path.dirname(os.path.abspath(__file__))
calls, ivs, res, comps, flows, order = pickle.load(open(D + "/lib.pkl", "rb"))
C = {m: c for m, c in calls.items() if c["s"] == 327}
ids = {}
for m, c in C.items():
    for b in c["b"]:
        if b[0] == "tu": ids[b[2]] = m
inp = {}; out = {}
for p in glob.glob(os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/*.jsonl")):
    for line in open(p, errors="replace"):
        if '"tool_use' not in line and '"tool_result"' not in line: continue
        r = json.loads(line)
        if r.get("type") not in ("assistant", "user"): continue
        cc = (r.get("message") or {}).get("content")
        if not isinstance(cc, list): continue
        for x in cc:
            if not isinstance(x, dict): continue
            if x.get("type") == "tool_use" and x.get("id") in ids:
                inp[x["id"]] = (x.get("name"), x.get("input") or {}, os.path.basename(p)[:8], r.get("timestamp"))
            elif x.get("type") == "tool_result" and x.get("tool_use_id") in ids and x["tool_use_id"] not in out:
                t = x.get("content")
                if isinstance(t, list): t = "\n".join((y.get("text") or "") for y in t if isinstance(y, dict))
                out[x["tool_use_id"]] = (str(t or ""), bool(x.get("is_error")), r.get("timestamp"))
# per-mid seconds
T = collections.defaultdict(lambda: [0.0, 0.0, 0.0])  # model, tool, other (active only)
IDLE = []
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if s != 327: continue
    if mid in C and d <= 300:
        T[mid][0 if sk == "model" else 1 if sk.startswith("tool:") else 2] += d
pickle.dump((C, ids, inp, out, dict(T)), open(D + "/s327.pkl", "wb"))
print("calls", len(C), "tool_use ids", len(ids), "inputs", len(inp), "results", len(out))
print(collections.Counter(v[0] for v in inp.values()).most_common(30))
print(collections.Counter(v[2] for v in inp.values()).most_common())
S = collections.Counter();
for i, (n, a, s, t) in inp.items():
    if n == "Bash":
        cmd = a.get("command", "")
        for m in set(re.findall(r"scripts/ai-dlc/([\w.-]+\.sh)", cmd)): S[m] += 1
print(S.most_common(60))
