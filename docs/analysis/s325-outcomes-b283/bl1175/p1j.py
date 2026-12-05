"""Lines in s325-window Bash results (paired by id) that carry P1J, J3, the 25% ceiling (RI ceiling) or ac_inproc
fallbacks, counted by first 90 chars after digit/sha masking. Control: the token 'P1J' must appear in the shipped
validator text; negative: 'zzq-no-such-9'. Usage: python3 -I p1j.py"""
import json, glob, os, re, collections, datetime as dt
D = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
def ts(s): return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
a, b = ts("2026-11-29T22:01:02.570Z"), ts("2026-12-04T20:40:00Z")
uses, res = {}, {}
for f in glob.glob(D + "/**/*.jsonl", recursive=True):
    for line in open(f, errors="replace"):
        if '"tool_use"' not in line and '"tool_result"' not in line: continue
        try: r = json.loads(line)
        except Exception: continue
        t = r.get("timestamp")
        if not t or not (a < ts(t) <= b): continue
        c = (r.get("message") or {}).get("content")
        if not isinstance(c, list): continue
        for x in c:
            if not isinstance(x, dict): continue
            if x.get("type") == "tool_use" and x.get("name") == "Bash": uses[x["id"]] = (x.get("input") or {}).get("command", "")
            elif x.get("type") == "tool_result":
                cc = x.get("content"); res[x.get("tool_use_id")] = cc if isinstance(cc, str) else " ".join(i.get("text", "") for i in (cc or []) if isinstance(i, dict))
cnt = collections.Counter(); neg = 0
for i, cmd in uses.items():
    if i not in res or "validate-adversarial-convergence" not in cmd: continue
    for l in res[i].splitlines():
        if "zzq-no-such-9" in l: neg += 1
        if re.search(r"\bP1J\b", l):
            cnt[re.sub(r"[0-9a-f]{7,}|\d+", "#", l.strip())[:90]] += 1
for k, v in cnt.most_common(25): print(v, "|", k)
print("distinct P1J line shapes:", len(cnt), " lines:", sum(cnt.values()), " negative control zzq:", neg)
