"""BL-541 item 3: wake count of the serial remediator's join (re-implements the batch-261 counter's stated method).
Per lead (top-level) transcript: executed Bash/ctx_execute tool_use (deduped by id, paired with a tool_result that is
not is_error) whose command names wait-for-deliverable.sh; a REPAIR-RECORD JOIN = such a call with a target path matching
-repair-p<N>.md outside shards/ and none of --status/--mark-repair/--mark/--help/--dispatch-ts (after stripping $(...--dispatch-ts X));
a WAKE = first record (queue-operation enqueue or user) carrying <tool-use-id>ID</tool-use-id> (backgrounded calls only).
usage: wakes.py <filelist> <t0> <t1>  -> per-session lines + totals; arm timestamp decides the window."""
import json, re, sys, collections
files = [l.strip() for l in open(sys.argv[1]) if l.strip()]
t0, t1 = sys.argv[2], sys.argv[3]
import os
TGT = re.compile(os.environ.get("WAKES_TGT") or r"(?<![\w/-])((?:[\w./-]*/)?[\w.-]*-repair-p\d+\.md)")
SKIP = re.compile(r"--status|--mark-repair|--mark\b|--help|--dispatch-ts")
tot = collections.Counter()
rows = []
for f in files:
    uses, res, wake = {}, {}, {}
    nwfd = 0
    for ln in open(f, errors="replace"):
        has_wfd = "wait-for-deliverable" in ln
        has_n = "<tool-use-id>" in ln
        if not (has_wfd or has_n or '"tool_result"' in ln): continue
        try: r = json.loads(ln)
        except Exception: continue
        if not isinstance(r, dict): continue
        ts = r.get("timestamp", "")
        if r.get("type") == "queue-operation" and r.get("operation") == "enqueue" and isinstance(r.get("content"), str):
            for m in re.finditer(r"<tool-use-id>([^<]+)</tool-use-id>", r["content"]):
                wake.setdefault(m.group(1), ts)
            continue
        m = r.get("message")
        c = m.get("content") if isinstance(m, dict) else None
        if isinstance(c, str):
            for mm in re.finditer(r"<tool-use-id>([^<]+)</tool-use-id>", c): wake.setdefault(mm.group(1), ts)
            continue
        if not isinstance(c, list): continue
        for b in c:
            if not isinstance(b, dict): continue
            if b.get("type") == "text" and isinstance(b.get("text"), str) and "<tool-use-id>" in b["text"]:
                for mm in re.finditer(r"<tool-use-id>([^<]+)</tool-use-id>", b["text"]): wake.setdefault(mm.group(1), ts)
            if b.get("type") == "tool_use" and b.get("name") in ("Bash", "mcp__plugin_context-mode_context-mode__ctx_execute"):
                inp = b.get("input") if isinstance(b.get("input"), dict) else {}
                cmd = inp.get("command") or inp.get("code") or ""
                if "wait-for-deliverable.sh" in cmd:
                    if b["id"] not in uses or (not uses[b["id"]][0] and ts):
                        uses[b["id"]] = (ts, cmd, bool(inp.get("run_in_background")))
            elif b.get("type") == "tool_result":
                cc = b.get("content")
                if isinstance(cc, list): cc = " ".join(x.get("text", "") for x in cc if isinstance(x, dict))
                res[b.get("tool_use_id")] = (bool(b.get("is_error")), str(cc or ""))
    sess = f.split("/")[-1][:8]
    nj = nb = nw = 0
    wl = []
    for tid, (ts, cmd, bg) in sorted(uses.items(), key=lambda kv: kv[1][0]):
        if not (t0 <= ts <= t1): continue
        if tid not in res or res[tid][0]: continue
        tot["wfd_calls"] += 1
        c2 = re.sub(r"\$\([^)]*--dispatch-ts[^)]*\)", "", cmd)
        if SKIP.search(c2): continue
        mt = TGT.search(c2)
        if not mt or "/shards/" in mt.group(1) or mt.group(1).startswith("shards/"): continue
        nj += 1
        bgr = bg and "background" in res[tid][1]
        w = wake.get(tid)
        mode = "complete-repair+dispatch" if ("--complete-repair" in c2 and "--dispatch" in c2) else ("complete+dispatch" if ("--complete" in c2 and "--dispatch" in c2) else "since/plain")
        if bgr: nb += 1
        if bgr and w: nw += 1
        wl.append((ts[11:19], mt.group(1).split("/")[-1][:34], mode, "bg" if bgr else "fg", w[11:19] if w else "-"))
        tot["mode:" + mode] += 1
    if nj:
        rows.append((sess, nj, nb, nw, wl))
    tot["joins"] += nj; tot["bg"] += nb; tot["wakes"] += nw
passes = set()
for sess, nj, nb, nw, wl in rows:
    for w in wl: passes.add((sess, w[1].replace("-repair-p", "|").split("|")[0]))
    print(f"{sess} joins {nj} bg {nb} wakes {nw}")
print("TOTAL", dict(tot), "distinct (session, record family) passes:", len(passes))
if len(sys.argv) > 4:
    for sess, nj, nb, nw, wl in rows:
        for w in wl: print(sess, *w)
