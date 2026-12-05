"""Full command and result of the architecture-party gen-round-briefs calls (2026-12-02T10:45Z, 10:55Z) and of the stories-party ones (2026-12-03T05:14-05:23Z)."""
import json, glob, os, re
D = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
want = ("2026-12-02T10:45", "2026-12-02T10:55", "2026-12-03T05:14", "2026-12-03T05:23")
uses = {}; res = {}
for f in glob.glob(D + "/*.jsonl"):
    for line in open(f, errors="replace"):
        if not any(w in line for w in want) and '"tool_result"' not in line: continue
        try: r = json.loads(line)
        except Exception: continue
        c = (r.get("message") or {}).get("content")
        if not isinstance(c, list): continue
        for x in c:
            if not isinstance(x, dict): continue
            if x.get("type") == "tool_use" and x.get("name") == "Bash" and str(r.get("timestamp", "")).startswith(want):
                cmd = (x.get("input") or {}).get("command", "")
                if "gen-round-briefs" in cmd and "party" in cmd: uses[x["id"]] = (r["timestamp"], cmd)
            elif x.get("type") == "tool_result":
                cc = x.get("content"); res[x.get("tool_use_id")] = (x.get("is_error"), cc if isinstance(cc, str) else " ".join(i.get("text", "") for i in (cc or []) if isinstance(i, dict)))
for i, (t, cmd) in sorted(uses.items(), key=lambda kv: kv[1][0]):
    m = re.search(r"gen-round-briefs\.sh.*?(?=\n\S|$)", cmd, re.S)
    print("==", t, "\nCMD:", re.sub(r"\s+", " ", m.group(0) if m else cmd)[:600])
    e, o = res.get(i, (None, "UNPAIRED"))
    print("ERR:", e, "\nOUT:", o[:700])
