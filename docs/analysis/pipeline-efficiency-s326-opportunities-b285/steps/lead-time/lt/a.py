import pickle, collections, json, datetime as dt, statistics as S, sys
calls, ivs, res, comps, flows, order = pickle.load(open("lib2.pkl", "rb"))
SPS = (323, 324, 325, 326)
STORIES = {323: 18, 324: 19, 325: 10, 326: 10}
OUT = "/private/tmp/claude-501/s/585330788598/scratchpad/out/"
def mg(m):
    if not m: return "?"
    if "opus" in m: return "opus"
    if "sonnet" in m: return "sonnet"
    if "synthetic" in m: return "synth"
    if "deepseek" in m: return "deepseek41"
    if m.startswith("qwen4"): return "qwen4a3b"
    return "qwen38flash"
# per-mid times
t = collections.defaultdict(lambda: [0.0, 0.0, 0.0, 0.0, 0.0])  # act model tool idle gap
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if mid is None: continue
    x = t[mid]
    if d <= 300:
        x[0] += d
        if sk == "model": x[1] += d
        elif sk.startswith("tool:"): x[2] += d
    else: x[4] += d
# ---- 1. per sprint totals by sub-kind
print("== 1. per sprint active (<=300 s intervals) by sub-kind, pipeline bucket")
ag = collections.defaultdict(collections.Counter)
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if s in SPS and d <= 300:
        k = sk if not sk.startswith("tool:") else "tool"
        ag[s][k] += d; ag[s]["all"] += d
for s in SPS:
    n = sum(1 for c in calls.values() if c["s"] == s)
    a = ag[s]
    print(s, "calls %d (%.0f/story)" % (n, n / STORIES[s]), "active %.1f h" % (a["all"] / 3600), " ".join("%s %.2f" % (k, v / 3600) for k, v in a.most_common() if k != "all"),
          "| model h/story %.2f tool h/story %.2f" % (a["model"] / 3600 / STORIES[s], a["tool"] / 3600 / STORIES[s]))
# ---- 2. per model group
print("== 2. per model group: calls, model h, out Mtok, mean s/call, median s/call, s/1k, LS fit time=a+b*out (calls with 0<t<=300)")
def fit(xs, ys):
    n = len(xs); mx = sum(xs) / n; my = sum(ys) / n
    sxx = sum((x - mx) ** 2 for x in xs)
    if sxx == 0: return (my, 0)
    b = sum((x - mx) * (y - my) for x, y in zip(xs, ys)) / sxx
    return (my - b * mx, b)
G = collections.defaultdict(list)
for m, c in calls.items():
    if c["s"] in SPS and 0 < t[m][1] <= 300:
        G[(c["s"], mg(c["model"]))].append((t[m][1], c["uu"][3], c["uu"][0] + c["uu"][1] + c["uu"][2], c["step"].split("[")[0]))
for k in sorted(G):
    l = G[k]
    if len(l) < 30: continue
    ts = [x[0] for x in l]; os_ = [x[1] for x in l]
    a, b = fit(os_, ts)
    print(k, "n %d model h %.2f out %.2fM mean %.1fs median %.1fs s/1k %.2f | fit a=%.2fs b=%.2f s/1k | median out tok %d mean ctx %dk" % (
        len(l), sum(ts) / 3600, sum(os_) / 1e6, S.mean(ts), S.median(ts), sum(ts) / max(1, sum(os_)) * 1000, a, b * 1000, S.median(os_), S.mean(x[2] for x in l) / 1000))
# ---- 3. matched step x model, s325 vs s326
print("== 3. step x model groups: calls, model h, mean s/call, out tok/call (s325, s326)")
H = collections.defaultdict(lambda: [0, 0.0, 0, 0.0, 0.0])
for m, c in calls.items():
    if c["s"] in (325, 326):
        k = (c["s"], c["step"].split("[")[0], mg(c["model"])); h = H[k]; h[0] += 1; h[1] += t[m][1]; h[2] += c["uu"][3]; h[3] += t[m][2]; h[4] += t[m][0]
for k in sorted(H):
    h = H[k]
    if h[0] >= 40: print(k, "calls %d model %.2fh tool %.2fh s/call %.1f out/call %d" % (h[0], h[1] / 3600, h[3] / 3600, h[1] / h[0], h[2] / h[0]))
# ---- 4. by call class and by first tool name
print("== 4. class: calls and active h per sprint")
C = collections.defaultdict(lambda: [0, 0.0])
for m, c in calls.items():
    if c["s"] in SPS: k = (c["s"], c["cls"]); C[k][0] += 1; C[k][1] += t[m][0]
for cl in sorted(set(k[1] for k in C)):
    print("%-20s" % cl, " | ".join("s%d %5d %.2fh" % (s, C[(s, cl)][0], C[(s, cl)][1] / 3600) for s in SPS))
print("== 4b. activity (first tool name of the call) : calls, active h (model+tool+wake of that call)")
T = collections.defaultdict(lambda: [0, 0.0, 0.0, 0.0])
for m, c in calls.items():
    if c["s"] in SPS:
        names = [b[1] for b in c["b"] if b[0] == "tu"]
        n = names[0] if names else "(text-only)"
        if n.startswith("mcp__plugin_context-mode"): n = "ctx_" + n.split("__")[-1].replace("ctx_", "")
        k = (c["s"], n); x = T[k]; x[0] += 1; x[1] += t[m][0]; x[2] += t[m][1]; x[3] += t[m][2]
tops = collections.Counter()
for (s, n), x in T.items(): tops[n] += x[0]
for n, _ in tops.most_common(14):
    print("%-18s" % n, " | ".join("s%d %5d %.2fh(m %.2f t %.2f)" % (s, T[(s, n)][0], T[(s, n)][1] / 3600, T[(s, n)][2] / 3600, T[(s, n)][3] / 3600) for s in SPS))
# ---- 5. idle-wait with / without a subagent running
print("== 5. idle-wait (<=300 s intervals after a turn end) overlapped by a running subagent")
sp_iv = collections.defaultdict(list)
for l in open(OUT + "spawns.jsonl"):
    r = json.loads(l)
    if r.get("start") and r.get("end"):
        a = dt.datetime.fromisoformat(r["start"].replace("Z", "+00:00")).timestamp(); b = dt.datetime.fromisoformat(r["end"].replace("Z", "+00:00")).timestamp()
        sp_iv[r["sprint"]].append((a, b))
def merged(l):
    l = sorted(l); out = []
    for a, b in l:
        if out and a <= out[-1][1]: out[-1][1] = max(out[-1][1], b)
        else: out.append([a, b])
    return out
import bisect
M = {s: merged(sp_iv[s] + sp_iv.get(s - 1, [])[-0:] if False else sp_iv[s]) for s in sp_iv}
Mall = merged([x for s in (322, 323, 324, 325, 326, 327) for x in sp_iv.get(s, [])])
starts = [a for a, b in Mall]
def overlap(a, b):
    i = bisect.bisect_right(starts, a) - 1
    tot = 0.0
    for j in range(max(i, 0), len(Mall)):
        x, y = Mall[j]
        if x >= b: break
        tot += max(0.0, min(b, y) - max(a, x))
    return tot
idl = collections.defaultdict(lambda: [0, 0.0, 0.0])
for u, s, st, d, cls, mid, sk, ty, det, f in ivs:
    if s in SPS and sk == "idle-wait" and d <= 300 and d > 0:
        o = overlap(f - d, f); x = idl[s]; x[0] += 1; x[1] += d; x[2] += o
for s in SPS:
    x = idl[s]; print(s, "idle intervals %d total %.2f h; overlapped by a running agent %.2f h; NO agent running %.2f h (%.0f%%)" % (x[0], x[1] / 3600, x[2] / 3600, (x[1] - x[2]) / 3600, 100 * (x[1] - x[2]) / max(1, x[1])))
# control: spawn intervals are non-empty and some active interval overlaps
print("control: merged spawn intervals", len(Mall), "positive-overlap idle intervals present:", sum(1 for s in SPS if idl[s][2] > 0))
# ---- 6. compactions
print("== 6. compactions (cs=summary record excluded) per sprint, recovery")
for s in SPS:
    cs = [c for c in comps if c["s"] == s and not c.get("cs")]
    pt = [c["preTokens"] for c in cs if c.get("preTokens")]
    rec = [c for c in calls.values() if c["s"] == s and c["cls"] == "compaction-recovery"]
    rh = sum(t[m][0] for m, c in calls.items() if c["s"] == s and c["cls"] == "compaction-recovery") / 3600
    print(s, "compactions", len(cs), "preTokens median", int(S.median(pt)) if pt else None, "max", max(pt) if pt else None, "recovery calls %d active %.2f h (%.1f min/compaction)" % (len(rec), rh, 60 * rh / max(1, len(cs))))
