import re, os, statistics, collections, datetime, glob
D = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-c.aBEUe3/"
files = open(glob.glob(D + "rv.*/push.*")[0]).read().split()
def mt(f): return datetime.datetime.fromtimestamp(os.stat(f).st_mtime, datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
WIN = {"s324-before-0.1265.0": ("2026-11-20T04:17:36Z", "2026-11-27T01:43:00Z"), "s324-after-0.1265.0": ("2026-11-27T01:43:00Z", "2026-11-29T22:00:00Z")}
HDR = re.compile(r"^── (.+)$")
EL = re.compile(r"step elapsed (\d+)s")
out = {}
for w, (a, b) in WIN.items():
    per = {"pipeline": collections.defaultdict(list), "update": collections.defaultdict(list)}
    n = {"pipeline": 0, "update": 0}; blocked = {"pipeline": 0, "update": 0}; green = {"pipeline": 0, "update": 0}
    whole = {"pipeline": [], "update": []}
    for f in files:
        m = mt(f)
        if not (a <= m < b): continue
        try: lines = open(f, errors="replace").read().splitlines()
        except Exception: continue
        kind = "update" if any("self-update-push" in l for l in lines[:12]) else "pipeline"
        cur = None; got = []
        for l in lines:
            h = HDR.match(l)
            if h: cur = h.group(1)[:40]; continue
            e = EL.search(l)
            if e and cur: got.append((cur, int(e.group(1))))
        if not got: continue
        n[kind] += 1
        txt = "\n".join(lines)
        if "pre-push: all gates green" in txt: green[kind] += 1
        if "pre-push: BLOCKED" in txt: blocked[kind] += 1
        for s, v in got: per[kind][s].append(v)
        whole[kind].append(sum(v for _, v in got))
    print("==", w, "recovered push outputs with step lines:", n, "green", green, "blocked", blocked)
    for kind in ("pipeline", "update"):
        if not n[kind]: continue
        print(f"  {kind} n={n[kind]}: sum-of-step-seconds median {statistics.median(whole[kind]):.0f} (min {min(whole[kind])}, max {max(whole[kind])}), total {sum(whole[kind])}")
        for s, v in sorted(per[kind].items(), key=lambda x: -statistics.median(x[1]))[:6]:
            print(f"     {s:38} n={len(v):3d} median {statistics.median(v):5.0f} max {max(v):4d}")
print("control: files in list", len(files), "; negative token files:", sum(1 for f in files if "zzq-no-such-step-9" in open(f, errors="replace").read()))
