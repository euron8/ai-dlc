import os, json, collections, statistics as S
D = os.path.dirname(os.path.abspath(__file__)); R = os.path.dirname(D)
H = [json.loads(l) for l in open(R + "/out/hooks.jsonl")]
for sp in (325, 326, 327):
    h = [x for x in H if x["sprint"] == sp and x["kind"] == "lead"]
    ms = sum(x.get("ms") or 0 for x in h)
    g = collections.defaultdict(list)
    for x in h:
        if x.get("ms") is not None: g[(x["hook"], x["event"])].append(x["ms"])
    print("s%d lead hook records %d timed %d total %.2f h" % (sp, len(h), sum(len(v) for v in g.values()), ms / 3.6e6))
    for k, v in sorted(g.items(), key=lambda kv: -sum(kv[1]))[:14]:
        w = sorted(v)
        print("   %-42s %-16s n %6d total %.0f s med %.0f ms p90 %.0f max %.0f  n>=14s %d n>=280s %d" % (k[0][-42:], k[1], len(v), sum(v) / 1000, S.median(v), w[int(len(w) * .9)], w[-1], sum(1 for a in v if a >= 14000), sum(1 for a in v if a >= 280000)))
    # per tool event
    ev = collections.defaultdict(float); n = collections.Counter()
    for x in h:
        if x.get("ms") is not None: ev[x["event"]] += x["ms"] / 1000; n[x["event"]] += 1
    print("   by event", {k: (n[k], round(v)) for k, v in ev.items()})
    att = collections.Counter(x["att"] for x in h); print("   att kinds", att.most_common())
    b = collections.Counter()
    for x in h: b[x["hook"]] += x.get("bytes") or 0
    print("   bytes injected", [(k, round(v / 1e3)) for k, v in b.most_common(6)])
