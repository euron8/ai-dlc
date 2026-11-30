import json, re, collections, sys, datetime as dt
D = sys.argv[1]
R = [json.loads(l) for l in open(D + "/calls.jsonl")]
ET = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/engine-timeline.txt"
eng = []
for l in open(ET):
    m = re.match(r"(\S+) \S+ (0\.\d+\.0) ::", l)
    if m: eng.append((dt.datetime.fromisoformat(m.group(1)).timestamp(), m.group(2)))
def engine(t):
    e = "0.1177-0.1195(pre-branch)"
    for ts, v in eng:
        if t >= ts: e = v
    return e
def pct(v, p): v = sorted(v); return v[min(len(v) - 1, int(p * len(v)))] if v else 0
NAMED = {
 "git push": r"\bgit (?:-C \S+ )?push\b",
 "validate-spawn-ledger": r"validate-spawn-ledger\.sh",
 "validate-mutation-red": r"validate-mutation-red\.sh",
 "wait-for-deliverable": r"wait-for-deliverable\.sh",
 "snapshot-update": r"snapshot-update\.sh",
 "gate-transition": r"gate-transition\.sh",
 "gate-checkpoint": r"gate-checkpoint\.sh",
 "gate-run": r"gate-run\.sh",
 "pytest": r"pytest",
 "pytest-admission wrapper": r"pytest[_-]admission|pytest-footprint|admit",
 "check-owed-derivations": r"check-owed-derivations\.sh",
 "validate-escalation-resolution": r"validate-escalation-resolution\.sh",
 "layer-drift": r"layer-drift\.sh",
 "check-orphaned-fn": r"check-orphaned-fn\.sh",
 "merge-review-shards": r"merge-review-shards\.sh",
}
print("== named families (Bash, executed results; err = is_error)")
for S in (323, 324):
    for kind in ("lead", "sub"):
        for name, rx in NAMED.items():
            sel = [r for r in R if r["sprint"] == S and r["kind"] == kind and r["tool"] == "Bash" and re.search(rx, r["cmd"])]
            if not sel: continue
            L = [r["lat"] for r in sel]
            print(f"s{S} {kind:4} {name:30} n={len(sel):5d} total={sum(L):8.0f}s mean={sum(L)/len(L):6.1f}s med={pct(L,.5):6.1f} p90={pct(L,.9):6.1f} err={sum(r['err'] for r in sel)} >=600s={sum(1 for x in L if x>=600)}")
print("\n== lead git push by engine (s324) ; foreground proxy lat>=5s")
by = collections.defaultdict(list)
for r in R:
    if r["sprint"] == 324 and r["kind"] == "lead" and r["tool"] == "Bash" and re.search(NAMED["git push"], r["cmd"]):
        by[engine(r["t0"])].append(r["lat"])
for e, L in by.items():
    f = [x for x in L if x >= 5]
    print(f"{e:12} n={len(L):3d} total={sum(L):6.0f}s fg(>=5s) n={len(f)} mean={sum(f)/max(1,len(f)):6.1f}s")
print("\n== lead git push s324 by calendar day UTC: n, fg n, fg mean, max")
by = collections.defaultdict(list)
for r in R:
    if r["sprint"] == 324 and r["kind"] == "lead" and r["tool"] == "Bash" and re.search(NAMED["git push"], r["cmd"]):
        by[r["ts"][:10]].append(r["lat"])
for d, L in sorted(by.items()):
    f = [x for x in L if x >= 5]
    print(d, len(L), len(f), f"{sum(f)/max(1,len(f)):.1f}", f"{max(L):.0f}")
print("\n== validate-spawn-ledger sub by engine")
for S in (323, 324):
    by = collections.defaultdict(list)
    for r in R:
        if r["sprint"] == S and r["tool"] == "Bash" and re.search(NAMED["validate-spawn-ledger"], r["cmd"]):
            by[(r["kind"], engine(r["t0"]))].append(r["lat"])
    for e, L in sorted(by.items()):
        print(f"s{S} {e[0]} {e[1]:26} n={len(L):3d} mean={sum(L)/len(L):6.1f}s med={pct(L,.5):5.1f} max={max(L):.0f}")
print("\n== non-Bash tools")
for S in (323, 324):
    for kind in ("lead", "sub"):
        t = collections.defaultdict(lambda: [0, 0.0, 0])
        for r in R:
            if r["sprint"] == S and r["kind"] == kind:
                x = t[r["tool"]]; x[0] += 1; x[1] += r["lat"]; x[2] += r["err"]
        print(f"s{S} {kind}: " + "; ".join(f"{k.replace('mcp__plugin_context-mode_context-mode__','ctx_')} {v[0]}x {v[1]:.0f}s err{v[2]}" for k, v in sorted(t.items(), key=lambda kv: -kv[1][1])))
print("\n== Read: executed vs denied/error")
for S in (323, 324):
    for kind in ("lead", "sub"):
        rd = [r for r in R if r["sprint"] == S and r["kind"] == kind and r["tool"] == "Read"]
        ok = [r for r in rd if not r["err"]]; bad = [r for r in rd if r["err"]]
        kinds = collections.Counter()
        for r in bad:
            h = r["head"]
            kinds["over-limit/16KB" if re.search(r"16|exceeds|too large|limit", h, re.I) else "denied/other" if re.search(r"denied|hook|blocked|context-mode", h, re.I) else "other-err"] += 1
        print(f"s{S} {kind}: Read total {len(rd)} executed {len(ok)} ({sum(r['lat'] for r in ok):.0f}s) err {len(bad)} ({sum(r['lat'] for r in bad):.0f}s) {dict(kinds)}")
print("\n== Yield / advisor / Agent")
for S in (323, 324):
    for kind in ("lead", "sub"):
        for tool in ("Yield", "mcp__advisor__consult", "Agent"):
            sel = [r for r in R if r["sprint"] == S and r["kind"] == kind and r["tool"] == tool]
            if sel:
                L = [r["lat"] for r in sel]
                print(f"s{S} {kind} {tool}: n={len(sel)} total={sum(L):.0f}s mean={sum(L)/len(L):.0f}s p90={pct(L,.9):.0f}s max={max(L):.0f} err={sum(r['err'] for r in sel)}")
