"""ev.py <jsonl> <outprefix> : paired tool calls with durations; asks; pushes; human messages.
Outputs <prefix>.calls.tsv (ts_use, ts_res, secs, name, err, first 200 chars of input), <prefix>.humans.txt"""
import json, sys, datetime
src, pre = sys.argv[1], sys.argv[2]
def P(ts):
    return datetime.datetime.strptime(ts[:19], "%Y-%m-%dT%H:%M:%S")
use = {}
calls = []
humans = []
for l in open(src):
    try:
        d = json.loads(l)
    except Exception:
        continue
    ts = d.get("timestamp", "")
    at = d.get("attachment")
    if d.get("type") == "attachment" and isinstance(at, dict) and at.get("type") == "queued_command" and (at.get("origin") or {}).get("kind") == "human" and isinstance(at.get("prompt"), str) and ts:
        humans.append((ts, at["prompt"]))
        continue
    m = d.get("message") or {}
    c = m.get("content")
    if not isinstance(c, list):
        if m.get("role") == "user" and isinstance(c, str) and ts:
            humans.append((ts, c))
        continue
    for b in c:
        if not isinstance(b, dict):
            continue
        if b.get("type") == "tool_use":
            use[b["id"]] = (ts, b["name"], json.dumps(b["input"]))
        elif b.get("type") == "tool_result":
            u = use.get(b.get("tool_use_id"))
            if u:
                cc = b.get("content")
                if isinstance(cc, list):
                    cc = " ".join(x.get("text", "") for x in cc if isinstance(x, dict))
                calls.append((u[0], ts, u[1], bool(b.get("is_error")), u[2], str(cc)))
        elif b.get("type") == "text" and m.get("role") == "user" and ts:
            humans.append((ts, b["text"]))
with open(pre + ".calls.tsv", "w") as f:
    for u, r, n, e, i, cc in calls:
        try:
            s = (P(r) - P(u)).total_seconds()
        except Exception:
            s = -1
        f.write("%s\t%s\t%d\t%s\t%d\t%s\t%s\n" % (u[:19], r[:19], s, n, e, i[:300].replace("\t", " ").replace("\n", " "), cc[:200].replace("\t", " ").replace("\n", " ")))
with open(pre + ".humans.txt", "w") as f:
    for ts, t in humans:
        f.write("%s %s\n" % (ts[:19], t[:600].replace("\n", " ")))
print(len(calls), "calls", len(humans), "human-ish")
