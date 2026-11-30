import json, collections
f = "/Users/n8/.claude/projects/-Users-n8-git-graph/68cf8de7-afa4-4316-98a6-8ffc32589be0.jsonl"
c = collections.Counter(); ids = {}; res = {}
ex = []
for ln in open(f, errors="replace"):
    try: r = json.loads(ln)
    except Exception: continue
    m = r.get("message")
    cc = m.get("content") if isinstance(m, dict) else None
    if not isinstance(cc, list): continue
    for b in cc:
        if not isinstance(b, dict): continue
        if b.get("type") == "tool_use" and b.get("name") == "Bash":
            cmd = (b.get("input") or {}).get("command", "")
            if "wait-for-deliverable.sh" in cmd:
                ids[b["id"]] = r.get("timestamp"); c["use"] += 1
                if len(ex) < 2: ex.append(cmd[:200])
        if b.get("type") == "tool_result":
            res[b.get("tool_use_id")] = bool(b.get("is_error"))
c["with_result"] = sum(1 for i in ids if i in res)
c["with_ok_result"] = sum(1 for i in ids if i in res and not res[i])
c["no_ts"] = sum(1 for v in ids.values() if not v)
print(c); print(ex)
ts = sorted(v for v in ids.values() if v); print(ts[:2], ts[-2:])
