import json, os, re, glob, collections
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
W = {"s323": ("2026-11-12T13:45:38Z", "2026-11-20T04:17:36Z"), "s324": ("2026-11-20T04:17:37Z", "2026-11-29T22:00:00Z")}
rx = re.compile(r'gate-checkpoint\.sh[^"\n]{0,200}?\b(open|close|record|done|list)\b')
rt = re.compile(r'gate-transition\.sh')
cnt = {k: collections.Counter() for k in W}
for f in glob.glob(ROOT + "/*.jsonl"):
    with open(f, errors="replace") as fh:
        for line in fh:
            if '"tool_use"' not in line or 'gate-' not in line: continue
            try: d = json.loads(line)
            except Exception: continue
            t = d.get("timestamp", "")
            k = next((s for s, (a, b) in W.items() if a <= t <= b), None)
            if not k: continue
            for c in (d.get("message") or {}).get("content") or []:
                if not isinstance(c, dict) or c.get("type") != "tool_use" or c.get("name") != "Bash": continue
                cmd = (c.get("input") or {}).get("command", "")
                for m in rx.finditer(cmd): cnt[k]["checkpoint " + m.group(1)] += 1
                if rt.search(cmd): cnt[k]["gate-transition"] += 1
for k in W: print(k, dict(sorted(cnt[k].items())))
