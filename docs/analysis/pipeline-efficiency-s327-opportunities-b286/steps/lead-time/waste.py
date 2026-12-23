import os, pickle, json, collections, datetime, re, statistics as S
D = os.path.dirname(os.path.abspath(__file__))
calls, ivs, res, comps, flows, order = pickle.load(open(D + "/lib.pkl", "rb"))
C, ids, inp, out, T = pickle.load(open(D + "/s327.pkl", "rb"))
CL, span, ref, bym = pickle.load(open(D + "/cls.pkl", "rb"))
def ep(s): return datetime.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
dur = {i: (ep(out[i][2]) - ep(inp[i][3])) if out[i][2] and inp[i][3] else 0.0 for i in inp if i in out}; print("untimed", sum(1 for i in inp if not (out[i][2] and inp[i][3])))
def cmd(i): return str(inp[i][1].get("command") or "")
def secsm(ms): return sum(sum(T.get(m, [0,0,0])) for m in ms)
# pause flag
pf = [i for i in inp if "pipeline-paused.flag" in cmd(i)]
alone = [i for i in pf if re.sub(r"\s*cd [^;&\n]+(&&|;|\n)\s*", "", cmd(i)).strip().startswith("rm -f") and len(cmd(i).strip().split("\n")) <= 2 and ";" not in cmd(i).split("rm -f")[1]]
print("pause-flag calls", len(pf), "rm-only", len(alone), "sec model+tool", round(secsm(set(ids[i] for i in alone))))
# ListAgents / sleeps / wait
W = [i for i in inp if "wait-for-deliverable" in cmd(i)]
print("ListAgents", sum(1 for v in inp.values() if v[0] == "ListAgents"), "wait-for-deliverable calls", len(W), "tool s %.0f med %.1f" % (sum(dur[i] for i in W), S.median(dur[i] for i in W)), "model s of those calls %.0f" % sum(T.get(ids[i],[0,0,0])[0] for i in W))
md = collections.Counter(re.findall(r"wait-for-deliverable\.sh\s+(--[\w-]+)", " ".join(cmd(i) for i in W))); print("  modes", md.most_common())
sl = [i for i in inp if re.search(r"(^|[;&|]\s*|\bdo\s+)sleep \d", cmd(i))]
print("Bash with sleep", len(sl), "tool s %.0f" % sum(dur[i] for i in sl))
poll = [i for i in inp if re.search(r"tasks/\w+\.output", cmd(i) + str(inp[i][1].get("file_path") or ""))]
print("reads of task .output", len(poll), "sec %.0f" % secsm(set(ids[i] for i in poll)))
tb = collections.Counter((inp[i][2], str(inp[i][1].get("file_path"))[-30:]) for i in inp if inp[i][0]=="Read" and str(inp[i][1].get("file_path")).endswith(".output"))
print("  top polled output", tb.most_common(4))
# identical repeats
k = collections.defaultdict(list)
for i in inp:
    n, a, s, t = inp[i]
    if n in ("Read", "Bash", "mcp__plugin_context-mode_context-mode__ctx_execute"):
        k[(s, n, json.dumps({x: y for x, y in a.items() if x != "description"}, sort_keys=True))].append(i)
rep = {kk: v for kk, v in k.items() if len(v) > 1}
ex = sum(len(v) - 1 for v in rep.values())
print("identical repeat calls (same session, same input)", ex, "keys", len(rep), "sec of repeats %.0f" % sum(secsm([ids[i] for i in sorted(v, key=lambda i: inp[i][3])[1:]]) for v in rep.values()))
for kk, v in sorted(rep.items(), key=lambda kv: -len(kv[1]))[:10]:
    print("   %d x %s %s" % (len(v), kk[1][:6], re.sub(r"\s+", " ", kk[2])[:110]))
# denied
d = collections.Counter(); ds = collections.defaultdict(set)
for m, r in ref.items():
    if r.startswith("hook:") or r.startswith("harness:"): d[r] += 1; ds[r].add(m)
for r, n in d.most_common(): print("denied", n, r, "sec %.0f" % secsm(ds[r]))
# long calls
L = sorted((i for i in dur if dur[i] > 120), key=lambda i: -dur[i])
print("calls >120s", len(L), "total h %.2f" % (sum(dur[i] for i in L) / 3600))
g = collections.Counter(); gs = collections.Counter()
for i in L:
    n, a, s, t = inp[i]
    f = re.findall(r"scripts/ai-dlc/([\w.-]+?)\.sh", cmd(i))
    key = f[0] if f else (n if n != "Bash" else "Bash:" + (re.findall(r"\b(git commit|git push|git)\b", cmd(i)) or ["other"])[0])
    g[key] += 1; gs[key] += dur[i]
for key, v in gs.most_common(): print("   %-40s n %d %.0f s" % (key, g[key], v))
for i in L[:15]:
    n, a, s, t = inp[i]
    print("   %5.0fs %s %s %s" % (dur[i], t[:19], n[:12], re.sub(r"\s+", " ", cmd(i) or str(a.get("description") or ""))[:100]))
# gate calls
for name in ("gate-run", "gate-checkpoint", "gate-slice", "handoff-run", "validate-adversarial-convergence", "join-remediator-shards"):
    v = [dur[i] for i in inp if i in dur and name + ".sh" in cmd(i) and not out[i][1]]
    if v: print("dur", name, "n", len(v), "med %.1f p90 %.1f sum %.0f" % (S.median(v), sorted(v)[int(len(v)*.9)], sum(v)))
gc = [i for i in inp if "git commit" in cmd(i)]
print("git commit calls", len(gc), "med %.1f sum %.0f" % (S.median(dur[i] for i in gc), sum(dur[i] for i in gc)))
# recovery window per compaction
ORDER = collections.defaultdict(list)
for m, c in C.items(): ORDER[c["u"]].append(m)
for u in ORDER: ORDER[u].sort(key=lambda m: C[m]["i"])
W_ = []; N = []; RD = collections.Counter()
for cp in comps:
    if cp["s"] != 327 or cp.get("cs") or cp["u"] not in ORDER: continue
    after = [m for m in ORDER[cp["u"]] if C[m]["t0"] >= cp["f"]]
    n = 0; end = cp["f"]
    for m in after:
        ii = bym.get(m, [])
        txt = " ".join(str(inp[i][1].get("file_path") or "") + " " + cmd(i) for i in ii)
        rec = (not ii) or CL[m].startswith("f ") or m in ref and ref[m] == "hook:post-compact-recovery" or all(inp[i][0] in ("Read", "ToolSearch") or "ctx_" in inp[i][0] for i in ii) or "pipeline-snapshot.md" in txt and "snapshot-update" not in txt
        if not rec: break
        n += 1; end = C[m]["t1"]
        for i in ii:
            fp = str(inp[i][1].get("file_path") or "")
            if fp and i in out: RD[os.path.basename(fp)] += len(out[i][0].encode())
    W_.append(end - cp["f"]); N.append(n)
print("recovery per compaction: n", len(W_), "med s %.0f mean %.0f total h %.2f calls med %d mean %.1f" % (S.median(W_), sum(W_)/len(W_), sum(W_)/3600, S.median(N), sum(N)/len(N)))
print("  recovery read KB per compaction:", [(a, round(b/1e3/len(W_),1)) for a, b in RD.most_common(9)], "total %.0f" % (sum(RD.values())/1e3/len(W_)))
# AskUserQuestion
A = [i for i in inp if inp[i][0] == "AskUserQuestion"]
print("AskUserQuestion", len(A), "errors", sum(out[i][1] for i in A), "tool s %.0f" % sum(dur[i] for i in A))
