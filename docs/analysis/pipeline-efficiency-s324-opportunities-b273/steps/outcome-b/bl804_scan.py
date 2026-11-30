"""BL-804 outcome scan (re-implements the batch-267 scratch counter's stated method; read-only).
Counts executed join/--mark calls whose tool_result (paired by tool_use_id, not is_error-dropped...) matches
`REFUSED: ... derivations: not replayed`, deduped by tool_use_id, then asks per refusal: did the same transcript
file show a later pass-result of join-remediator-shards.sh / wait-for-deliverable.sh --mark (no REFUSED:/FAIL:)
within the same file (= fixed in its own dispatch)?  Also reports, per refusal, the file kind (subagent or lead).
usage: bl804_scan.py <filelist> <t0> <t1>   (ISO Z bounds on the refusal record timestamp)"""
import json, re, sys, collections
files = [l.strip() for l in open(sys.argv[1]) if l.strip()]
t0, t1 = sys.argv[2], sys.argv[3]
KEY = re.compile(r"REFUSED: .{0,400}derivations: not replayed", re.S)
CMD = re.compile(r"join-remediator-shards\.sh|wait-for-deliverable\.sh\s+(?:\S+\s+)*--mark")
seen = {}
rows = []
for f in files:
    uses = {}
    results = []
    try:
        for ln in open(f, errors="replace"):
            try: r = json.loads(ln)
            except Exception: continue
            if not isinstance(r, dict): continue
            ts = r.get("timestamp", "")
            m = r.get("message")
            c = m.get("content") if isinstance(m, dict) else None
            if not isinstance(c, list): continue
            for b in c:
                if not isinstance(b, dict): continue
                if b.get("type") == "tool_use":
                    cmd = (b.get("input") or {}).get("command", "") if isinstance(b.get("input"), dict) else ""
                    uses[b.get("id")] = (ts, cmd)
                elif b.get("type") == "tool_result":
                    cc = b.get("content")
                    if isinstance(cc, list):
                        cc = " ".join(x.get("text", "") for x in cc if isinstance(x, dict))
                    results.append((ts, b.get("tool_use_id"), str(cc or "")))
    except OSError:
        continue
    # refusals
    for i, (ts, tid, txt) in enumerate(results):
        if tid in uses and CMD.search(uses[tid][1]) and KEY.search(txt):
            if tid in seen: continue
            seen[tid] = 1
            # later pass in the same file
            ok = False
            for ts2, tid2, txt2 in results[i + 1:]:
                if tid2 in uses and CMD.search(uses[tid2][1]) and "REFUSED:" not in txt2 and "FAIL:" not in txt2:
                    ok = True; break
            rows.append((ts, f.split("/")[-1][:40], "subagent" if "/subagents/" in f else "lead", ok, uses[tid][1][:70].replace("\n", " ")))
rows.sort()
sel = [r for r in rows if t0 <= r[0] <= t1]
print("window", t0, t1, "refusals", len(sel), "of", len(rows), "all-time in file set")
for r in sel: print(*r, sep=" | ")
print("fixed-in-dispatch (later pass in same file):", sum(1 for r in sel if r[3]), "of", len(sel))
print("kind:", dict(collections.Counter(r[2] for r in sel)))
print("per day:", dict(sorted(collections.Counter(r[0][:10] for r in sel).items())))
