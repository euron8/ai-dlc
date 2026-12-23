import os, pickle, json, collections, datetime
D = os.path.dirname(os.path.abspath(__file__)); S = os.path.dirname(D)
calls, ivs, res, comps, flows, order = pickle.load(open(D + "/lib.pkl", "rb"))
def ep(s): return datetime.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
sp = []
for l in open(S + "/out/spawns.jsonl"):
    r = json.loads(l)
    if r.get("start") and r.get("end"): sp.append((r["sprint"], ep(r["start"]), ep(r["end"])))
def merged(sprint):
    x = sorted((a, b) for s, a, b in sp if s == sprint); o = []
    for a, b in x:
        if o and a <= o[-1][1]: o[-1][1] = max(o[-1][1], b)
        else: o.append([a, b])
    return o
import bisect
for sprint in (324, 325, 327):
    M = merged(sprint); starts = [a for a, b in M]
    def over(a, b):
        t = 0; i = max(0, bisect.bisect_right(starts, a) - 1)
        while i < len(M) and M[i][0] < b:
            t += max(0, min(b, M[i][1]) - max(a, M[i][0])); i += 1
        return t
    agg = collections.Counter(); run = collections.Counter(); n = 0
    for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
        if s != sprint or d > 300: continue
        k = "tool" if sk.startswith("tool:") else sk
        if k == "tool" and mid and mid in calls:
            b = [x for x in calls[mid]["b"] if x[0] == "tu"]
            if any("wait-for-deliverable" in x[3] for x in b) or any(x[1] in ("Monitor",) for x in b): k = "tool-wait"
            elif any(x[1] == "Agent" for x in b): k = "tool-agent"
            elif any(x[1] == "AskUserQuestion" for x in b): k = "tool-ask"
        agg[k] += d; run[k] += over(f - d, f)
    print("s%d active h %.2f; spawns %d" % (sprint, sum(agg.values()) / 3600, sum(1 for x in sp if x[0] == sprint)))
    for k, v in agg.most_common():
        print("   %-12s %.2f h, with an agent running %.2f h, none %.2f h" % (k, v / 3600, run[k] / 3600, (v - run[k]) / 3600))
