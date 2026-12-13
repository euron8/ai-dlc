import pickle, collections, re
calls, ivs, res, comps, flows, order = pickle.load(open("lib2.pkl", "rb"))
t = collections.defaultdict(float)
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if mid is not None and d <= 300: t[mid] += d
KW = [("review shards", r"docs/reviews|shards/"), ("gate-adjudication", r"gate-adjudication"), ("gate-log", r"gate-log"), ("pending escalations", r"escalations/pending"), ("scratchpad/tmp/task output", r"/private/tmp|/tmp/|tasks/"), ("transcripts (~/.claude/projects)", r"\.claude/projects"), ("stories/planning artifacts", r"planning-artifacts|stories/"), ("implementation-artifacts", r"implementation-artifacts"), ("src/test code", r"\bsrc/|\btests?/|\.py\b|\.ts\b"), ("git state", r"git (status|log|diff|show|rev-parse|fetch)")]
for s in (325, 326):
    for cl in ("merge", "other"):
        A = collections.defaultdict(lambda: [0, 0.0]); n = 0; th = 0
        for m, c in calls.items():
            if c["s"] != s or c["cls"] != cl: continue
            tus = [b for b in c["b"] if b[0] == "tu"]
            if not tus or tus[0][1] not in ("Bash", "Read"): continue
            n += 1; th += t[m]
            txt = tus[0][3]; hit = "other-target"
            for k, rx in KW:
                if re.search(rx, txt): hit = k; break
            A[hit][0] += 1; A[hit][1] += t[m]
        print("== s%d class %s Bash/Read calls %d active %.2f h" % (s, cl, n, th / 3600))
        for k, v in sorted(A.items(), key=lambda kv: -kv[1][1]): print("   %-34s %5d %.2f h" % (k, v[0], v[1] / 3600))
# duplicate reads of same file+range in same unit and compaction epoch
import bisect
ep = collections.defaultdict(list)
for c in comps:
    if not c.get("cs"): ep[c["u"]].append(c["f"])
for u in ep: ep[u].sort()
seen = collections.defaultdict(int); dup = {325: [0, 0.0, 0], 326: [0, 0.0, 0]}; allr = {325: 0, 326: 0}
tt = {}
for tid, r in sorted(res.items(), key=lambda kv: kv[1]["t"]):
    if r["name"] != "Read" or r["mid"] not in calls: continue
    c = calls[r["mid"]]
    if c["s"] not in (325, 326): continue
    e = bisect.bisect(ep.get(r["u"], []), r["t"])
    key = (r["u"], e, r["summ"]); allr[c["s"]] += 1
    if seen[key]:
        x = dup[c["s"]]; x[0] += 1; x[1] += t[r["mid"]]; x[2] += r["b"]
    seen[key] += 1
for s in (325, 326): print("s%d identical Read (same file+offset+limit) repeated inside one compaction epoch: %d of %d Reads, call-active %.2f h, %.2f MB" % (s, dup[s][0], allr[s], dup[s][1] / 3600, dup[s][2] / 1e6))
