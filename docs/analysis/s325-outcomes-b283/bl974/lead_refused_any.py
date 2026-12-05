"""Second channel: every s325 LEAD tool_result (any tool, paired by id, not hook-denied) carrying 'REFUSED:' whose
tool_use is NOT itself a join/merge call -- i.e. a join/merge output read back from a file (cat/tail/grep/Read).
Prints t, tool, command/file head, distinct REFUSED lines. Control, same invocation: count of s325 lead results
with REFUSED: from join/merge calls themselves (must equal the 23 non-snapshot rows of join_refusals_lead_s325)."""
import collections, glob, json, os, re
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
WIN_END = os.environ.get("EXTRACT_WIN_END") or "2099"
E = "2026-11-29T22:01:02.570Z"
CMD = re.compile(r"(join-remediator-shards|merge-adversarial-shards)\.sh")
ctl = 0; seen = set()
for p in sorted(glob.glob(ROOT + "/*.jsonl")):
    uses = {}
    for l in open(p, errors="replace"):
        try: r = json.loads(l)
        except Exception: continue
        t = r.get("timestamp") or ""
        if t > WIN_END or t < E: continue
        c = (r.get("message") or {}).get("content")
        if not isinstance(c, list): continue
        for x in c:
            if not isinstance(x, dict): continue
            if x.get("type") == "tool_use":
                inp = x.get("input") or {}
                uses[x["id"]] = (t, x.get("name"), inp.get("command") or inp.get("file_path") or json.dumps(inp)[:200])
            elif x.get("type") == "tool_result" and x.get("tool_use_id") in uses:
                t0, nm, what = uses.pop(x["tool_use_id"]); cc = x.get("content"); cc = cc if isinstance(cc, str) else json.dumps(cc)
                if "REFUSED:" not in cc or "PreToolUse" in cc[:40]: continue
                direct = nm == "Bash" and CMD.search(what) and "--check-part" not in what and "--check-shard" not in what and "snapshot-update" not in what
                if direct: ctl += 1; continue
                lines = [y[:220] for y in re.findall(r"REFUSED:[^\n\\]*", cc)]
                new = [y for y in lines if y not in seen]
                for y in lines: seen.add(y)
                if new:
                    print("%s %s %s | %s" % (t0, os.path.basename(p)[:8], nm, what[:160].replace("\n", " ; ")))
                    for y in new: print("    ", y)
print("control: direct join/merge results with REFUSED:", ctl)
