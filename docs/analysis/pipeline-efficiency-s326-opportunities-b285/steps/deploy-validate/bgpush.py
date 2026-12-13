"""bgpush.py <jsonl> <t0> <t1>: duration of every git push (fg: result ts - use ts; bg: first task-notification ts for the tool-use id)."""
import json, sys, re, datetime
src, t0, t1 = sys.argv[1:4]
def P(ts):
    return datetime.datetime.strptime(ts[:19], "%Y-%m-%dT%H:%M:%S")
uses = {}; res = {}; notif = {}
for l in open(src):
    try:
        d = json.loads(l)
    except Exception:
        continue
    ts = d.get("timestamp", "")
    m = d.get("message") or {}
    c = m.get("content")
    if isinstance(c, list):
        for b in c:
            if not isinstance(b, dict):
                continue
            if b.get("type") == "tool_use" and b.get("name") == "Bash":
                cmd = b["input"].get("command", "")
                if re.search(r"git (-C \S+ )?push", cmd) and not cmd.startswith("cd "):
                    uses[b["id"]] = (ts, cmd[:90].replace("\n", " "), bool(b["input"].get("run_in_background")))
            elif b.get("type") == "tool_result":
                res.setdefault(b.get("tool_use_id"), ts)
            elif b.get("type") == "text" and "<tool-use-id>" in b.get("text", ""):
                for tid in re.findall(r"<tool-use-id>([^<]+)</tool-use-id>", b["text"]):
                    notif.setdefault(tid, ts)
    elif isinstance(c, str) and "<tool-use-id>" in c:
        for tid in re.findall(r"<tool-use-id>([^<]+)</tool-use-id>", c):
            notif.setdefault(tid, ts)
tot = 0; n = 0
for tid, (ts, cmd, bg) in sorted(uses.items(), key=lambda x: x[1][0]):
    if not (t0 <= ts <= t1):
        continue
    end = notif.get(tid) if bg else res.get(tid)
    dur = (P(end) - P(ts)).total_seconds() if end else None
    print(ts[11:19], "bg" if bg else "fg", dur, cmd[:70])
    if dur is not None:
        tot += dur; n += 1
print("n_timed", n, "total_s", tot)
