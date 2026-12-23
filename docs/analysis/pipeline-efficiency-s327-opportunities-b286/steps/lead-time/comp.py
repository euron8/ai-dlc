import os, pickle, collections, statistics as S, re
D = os.path.dirname(os.path.abspath(__file__))
calls, ivs, res, comps, flows, order = pickle.load(open(D + "/lib.pkl", "rb"))
C, ids, inp, out, T = pickle.load(open(D + "/s327.pkl", "rb"))
for sp in (324, 325, 327):
    cc = [c for c in comps if c["s"] == sp]
    a = [c for c in cc if not c.get("cs")]
    by = collections.defaultdict(list)
    for c in a: by[c["u"]].append(c["f"])
    gaps = []
    for v in by.values():
        v.sort(); gaps += [(y - x) / 60 for x, y in zip(v, v[1:])]
    pre = [c.get("preTokens") for c in a if c.get("preTokens")]
    post = [c.get("postTokens") for c in a if c.get("postTokens")]
    dur = [c.get("durationMs") for c in a if c.get("durationMs")]
    cl = [m for m, c in calls.items() if c["s"] == sp]
    print("s%d compactions %d trig %s preTok med %s post med %s dur med %s s total %.2fh gap med %.1f min calls/compaction %.0f" % (
        sp, len(a), dict(collections.Counter(c.get("trigger") for c in a)), S.median(pre) if pre else None, S.median(post) if post else None,
        S.median(dur) / 1000 if dur else None, sum(dur) / 3.6e6 if dur else 0, S.median(gaps) if gaps else 0, len(cl) / max(len(a), 1)))
    # context fill
    fl = [f for f in flows if f[1] == sp]
    g = collections.Counter(); n = collections.Counter()
    for u, s, ci, kind, name, det, b in fl:
        k = kind + ":" + (name if kind == "res" else name.split(":")[0])
        g[k] += b or 0; n[k] += 1
    tot = sum(g.values())
    u3 = collections.Counter();
    for m in cl:
        c = calls[m]
        for x in c["b"]:
            if x[0] == "tu": u3["tooluse " + x[1]] += len(x[3])
            elif x[0] == "th": u3["thinking"] += x[1]
            elif x[0] == "tx": u3["text"] += x[1]
    print("  inbound bytes %.1f MB (+ lead own: thinking %.1f MB, text %.2f MB) per compaction %.0f KB" % (tot / 1e6, u3["thinking"] / 1e6, u3["text"] / 1e6, (tot) / 1e3 / max(len(a), 1)))
    for k, v in g.most_common(12): print("    %-60s %.2f MB n %d" % (k[:60], v / 1e6, n[k]))
# s327 reads by file
rb = collections.Counter(); rn = collections.Counter(); full = collections.Counter()
for i, (nm, a, s, t) in inp.items():
    o = out.get(i)
    if not o or o[1]: continue
    fp = a.get("file_path")
    if nm == "Read" and fp:
        k = re.sub(r"^/Users/n8/git/graph/", "", fp)
        rb[k] += len(o[0].encode()); rn[k] += 1
        if not a.get("limit") and not a.get("offset"): full[k] += 1
print("Read calls ok", sum(rn.values()), "bytes %.2f MB" % (sum(rb.values()) / 1e6), "distinct files", len(rn))
print("top by bytes")
for k, v in rb.most_common(22): print("  %.0f KB n %d unbounded %d %s" % (v / 1e3, rn[k], full[k], k[-90:]))
print("top by count")
for k, v in rn.most_common(22): print("  n %d %.0f KB %s" % (v, rb[k] / 1e3, k[-90:]))
# categories of read bytes
cat = collections.Counter(); catn = collections.Counter()
for k, v in rb.items():
    c = ("step/skill/role/rule prose" if re.search(r"skills/|steps/|roles/|\.claude/rules|SKILL|digest|_gate", k) else
         "engine scripts/hooks" if re.search(r"scripts/|hooks/", k) else
         "snapshot" if "snapshot" in k else "planning artifacts" if "planning-artifacts" in k or k.startswith("docs/") else
         "briefs" if k.endswith(".brief") else "task output" if k.endswith(".output") else "other")
    cat[c] += v; catn[c] += rn[k]
for c, v in cat.most_common(): print("  cat %-28s %.2f MB n %d" % (c, v / 1e6, catn[c]))
# bash result bytes by script
g = collections.Counter(); n = collections.Counter()
for i, (nm, a, s, t) in inp.items():
    if nm == "Bash" and i in out:
        f = re.findall(r"scripts/ai-dlc/([\w.-]+?)\.sh", a.get("command", ""))
        k = f[0] if f else "(other bash: " + (re.findall(r"\b(cat|sed|grep|head|tail|ls|git|jq|awk|python3)\b", a.get("command", "")) or ["?"])[0] + ")"
        g[k] += len(out[i][0].encode()); n[k] += 1
print("bash result bytes %.2f MB" % (sum(g.values()) / 1e6))
for k, v in g.most_common(14): print("  %.0f KB n %d %s" % (v / 1e3, n[k], k))
