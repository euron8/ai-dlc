import json, re, collections, datetime as dt, statistics
D = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tools.CtxNI3/"
R = [json.loads(l) for l in open(D + "calls.jsonl")]
eng = []
for l in open("/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/engine-timeline.txt"):
    m = re.match(r"(\S+) \S+ (0\.\d+\.0) ::", l)
    if m: eng.append((dt.datetime.fromisoformat(m.group(1)).timestamp(), m.group(2)))
def engine(t):
    e = "pre"
    for ts, v in eng:
        if t >= ts: e = v
    return e
def script(c):
    m = re.search(r"scripts/(?:ai-dlc/)?([\w.-]+\.sh)", c) or re.search(r"\b([\w.-]+\.sh)\b", c)
    return m.group(1) if m else None
print("== scripts with mean>5 s and n>20, per sprint/kind (Bash, executed)")
for S in (323, 324):
    for kind in ("lead", "sub"):
        a = collections.defaultdict(list)
        for r in R:
            if r["sprint"] == S and r["kind"] == kind and r["tool"] == "Bash":
                s = script(r["cmd"])
                if s: a[s].append(r["lat"])
        rows = [(sum(v), s, len(v), sum(v) / len(v), statistics.median(v)) for s, v in a.items() if len(v) > 20 and sum(v) / len(v) > 5]
        print(f"s{S} {kind}:", "; ".join(f"{s} n={n} {t:.0f}s mean={m:.0f} med={md:.0f}" for t, s, n, m, md in sorted(rows, reverse=True)[:12]))
print("\n== slow validators by engine, s324 (lead+sub): n, mean s, median s")
for name in ("validate-escalation-resolution.sh", "check-owed-derivations.sh", "validate-mutation-red.sh", "layer-drift.sh", "check-orphaned-fn.sh", "gate-run.sh", "gate-transition.sh"):
    for S in (323, 324):
        by = collections.defaultdict(list)
        for r in R:
            if r["sprint"] == S and r["tool"] == "Bash" and name in r["cmd"] and "grep" not in r["cmd"][:5]:
                by[engine(r["t0"]) if S == 324 else "s323"].append(r["lat"])
        print(name, S, {k: (len(v), round(sum(v) / len(v), 1), round(statistics.median(v), 1)) for k, v in sorted(by.items()) if len(v) >= 3})
