"""Compact transcript timeline: tx.py <jsonl> <out> [t0] [t1]
One line per event: ts kind detail. Pairs tool_use with tool_result (is_error, duration via ts)."""
import json, sys
src, out = sys.argv[1], sys.argv[2]
t0 = sys.argv[3] if len(sys.argv) > 3 else ""
t1 = sys.argv[4] if len(sys.argv) > 4 else "9"
uses = {}
res = {}
recs = []
for l in open(src):
    try:
        d = json.loads(l)
    except Exception:
        continue
    recs.append(d)
f = open(out, "w")
def txt(c):
    if isinstance(c, str):
        return c
    s = []
    for b in c:
        if isinstance(b, dict):
            if b.get("type") == "text":
                s.append(b["text"])
            elif b.get("type") == "tool_result":
                cc = b.get("content")
                s.append("RESULT(%s%s): %s" % (b.get("tool_use_id", "")[-6:], " ERR" if b.get("is_error") else "", txt(cc) if cc else ""))
            elif b.get("type") == "tool_use":
                s.append("USE(%s) %s %s" % (b["id"][-6:], b["name"], json.dumps(b["input"])[:400]))
    return " ".join(s)
for d in recs:
    ts = d.get("timestamp", "")
    if not (t0 <= ts <= t1 + "z"):
        continue
    at = d.get("attachment")
    if d.get("type") == "attachment" and isinstance(at, dict) and at.get("type") == "queued_command" and (at.get("origin") or {}).get("kind") == "human" and isinstance(at.get("prompt"), str):
        f.write("%s %s %s\n" % (ts[:19], "u", at["prompt"].replace("\n", " ")[:int(sys.argv[5]) if len(sys.argv) > 5 else 300]))
        continue
    m = d.get("message") or {}
    role = m.get("role") or d.get("type")
    c = m.get("content")
    if c is None:
        continue
    t = txt(c).replace("\n", " ")
    f.write("%s %s %s\n" % (ts[:19], role[:1], t[:int(sys.argv[5]) if len(sys.argv) > 5 else 300]))
f.close()
