"""Trace s325 '- source: n/a' (lead --sources refusal 2026-12-01T22:25:19Z): which agent wrote it, into which file, and
the writer's per-part checks on that file. Reads tool_use inputs (Write/Edit/Bash) in all graph transcripts 2026-12-01."""
import glob, json, os, re
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
for p in sorted(glob.glob(ROOT + "/*.jsonl") + glob.glob(ROOT + "/*/subagents/agent-*.jsonl")):
    who = os.path.basename(p)[:-6]; uses = {}
    for l in open(p, errors="replace"):
        if "2026-12-01" not in l and "2026-12-02T0" not in l: continue
        if "source: n/a" not in l and "requirements-party-serial-repair-p1" not in l: continue
        try: r = json.loads(l)
        except Exception: continue
        t = r.get("timestamp") or ""
        if not ("2026-12-01T12" <= t <= "2026-12-01T23"): continue
        c = (r.get("message") or {}).get("content")
        if not isinstance(c, list): continue
        for x in c:
            if not isinstance(x, dict): continue
            if x.get("type") == "tool_use":
                inp = json.dumps(x.get("input") or {})
                if "source: n/a" in inp or ("requirements-party-serial-repair-p1" in inp and re.search(r"--mark|--check-part|file_path", inp)):
                    fp = (x.get("input") or {}).get("file_path") or (x.get("input") or {}).get("command", "")[:220]
                    print(t, who, x.get("name"), x["id"], "| source-n/a-in-input=%s" % ("source: n/a" in inp), "|", fp.replace("\n", " ; "))
                    uses[x["id"]] = 1
            elif x.get("type") == "tool_result" and x.get("tool_use_id") in uses:
                cc = x.get("content"); cc = cc if isinstance(cc, str) else json.dumps(cc)
                print("   RESULT", t, "is_error=%s" % x.get("is_error"), cc[:300].replace("\n", " ; "))
