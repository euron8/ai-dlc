import json, re, collections, datetime as dt
D = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tools.CtxNI3/"
A = [json.loads(l) for l in open(D + "admlines.jsonl")]
SP = {}
for l in open("/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/spawns.jsonl"):
    x = json.loads(l); SP[x["unit"]] = x
R = re.compile(r"(?:predicate:.*|headroom [\d.]+ GiB.*)REFUSED|admission: REFUSED|REFUSED (?:version|workers)|SUITE-ADMISSION: (?:QUEUED|ESCALATE|REFUSED)|step-down:", re.I)
def role(u): return SP.get(u, {}).get("role", "lead")
for S in (323, 324):
    print("=== S", S)
    # per result in non-Read tools: classify line
    classes = collections.Counter(); dist = collections.defaultdict(set); first = {}; last = {}
    for a in A:
        if a["sprint"] != S or a["tool"] == "Read": continue
        for ln in a["lines"]:
            if "REFUSED" in ln and ("predicate" in ln or "headroom" in ln):
                k = "predicate REFUSED"
            elif ln.startswith("admission: REFUSED") or "admission: REFUSED" in ln: k = "admission: REFUSED"
            elif "QUEUED" in ln and "SUITE-ADMISSION" in ln: k = "SUITE-ADMISSION QUEUED"
            elif "ESCALATE" in ln and "SUITE-ADMISSION" in ln: k = "SUITE-ADMISSION ESCALATE"
            elif "SUITE-ADMISSION: REFUSED" in ln: k = "SUITE-ADMISSION REFUSED(probe-only)"
            elif "step-down:" in ln or "stepped" in ln.lower(): k = "step-down line"
            elif ln.startswith("admission: ADMITTED") or "admission: ADMITTED" in ln: k = "admission: ADMITTED"
            else: continue
            classes[k] += 1
            key = (a["unit"], re.sub(r"\s+", " ", ln)[:200])
            dist[k].add(key)
            first.setdefault(a["unit"], a["ts"]); last[a["unit"]] = a["ts"]
    for k in classes: print(f"  {k:38} lines {classes[k]:5d} distinct(agent,line) {len(dist[k]):4d} agents {len({u for u,_ in dist[k]}):3d}")
    ref = dist["predicate REFUSED"] | dist["admission: REFUSED"] | dist["SUITE-ADMISSION QUEUED"]
    # distinct refused readings: predicate REFUSED lines (agent,predicate line)
    pr = dist["predicate REFUSED"]
    print("  distinct refused predicate readings", len(pr), "agents", len({u for u, _ in pr}))
    seat = collections.Counter(role(u) for u, _ in pr)
    print("  by seat", dict(seat.most_common()))
    hour = collections.Counter()
    for a in A:
        if a["sprint"] != S or a["tool"] == "Read": continue
        pass
    # agent waiting time first-to-last refusal per agent (predicate or queued)
    ts = collections.defaultdict(list)
    for a in A:
        if a["sprint"] != S or a["tool"] == "Read": continue
        if any(("REFUSED" in l and ("predicate" in l or "headroom" in l)) or ("SUITE-ADMISSION" in l and "QUEUED" in l) for l in a["lines"]):
            ts[a["unit"]].append(a["ts"])
    def T(s): return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
    tot = 0; rows = []
    for u, v in ts.items():
        span = (T(max(v)) - T(min(v))) / 60
        rows.append((span, u, len(v))); tot += span
    print("  agents with a refusal/queued result", len(ts), "first-to-last refusal span total min", round(tot))
    for span, u, n in sorted(rows, reverse=True)[:8]:
        print(f"    {span:7.1f} min n={n} {role(u)} {SP.get(u,{}).get('description','')[:50]}")
    d = collections.Counter(a["ts"][:10] for a in A if a["sprint"] == S and a["tool"] != "Read" and any("REFUSED" in l and "predicate" in l for l in a["lines"]))
    print("  refused-predicate results by day", dict(sorted(d.items())))
    hr = []
    for u, ln in pr:
        m = re.search(r"= ([\d.]+) GiB <= headroom ([\d.]+) GiB", ln)
        m2 = re.search(r"(\d+) x", ln)
        if m: hr.append((int(m2.group(1)), float(m.group(1)), float(m.group(2))))
    print("  refused readings by n:", collections.Counter(n for n, _, _ in hr))
