"""Item 15 on a pulled sprint: Bash calls (lead and nested, paired by id, is_error kept apart) whose command runs
merge-adversarial-shards.sh or validate-adversarial-convergence.sh; wall time = tool_result record timestamp minus
tool_use record timestamp. s324 window (2026-11-20T04:20:00Z .. 2026-11-29T22:01:02.570Z) against s325 (.. pin).
A compound command's other work is inside its time, so the figure is an upper bound per call. Usage: python3 -I merge.py"""
import json, glob, os, re, statistics, datetime as dt
D = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
def ts(s): return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
W = {324: (ts("2026-11-20T04:20:00Z"), ts("2026-11-29T22:01:02.570Z")), 325: (ts("2026-11-29T22:01:02.570Z"), ts("2026-12-04T20:40:00Z"))}
uses, res = {}, {}
for f in glob.glob(D + "/**/*.jsonl", recursive=True):
    for line in open(f, errors="replace"):
        if '"tool_use"' not in line and '"tool_result"' not in line: continue
        try: r = json.loads(line)
        except Exception: continue
        t = r.get("timestamp")
        if not t: continue
        c = (r.get("message") or {}).get("content")
        if not isinstance(c, list): continue
        for b in c:
            if not isinstance(b, dict): continue
            if b.get("type") == "tool_use" and b.get("name") == "Bash":
                uses[b["id"]] = (ts(t), (b.get("input") or {}).get("command", ""))
            elif b.get("type") == "tool_result":
                res[b.get("tool_use_id")] = (ts(t), bool(b.get("is_error")))
for name, pat in (("merge-adversarial-shards.sh", r"merge-adversarial-shards\.sh"), ("validate-adversarial-convergence.sh", r"validate-adversarial-convergence\.sh"),
                  ("control: snapshot-update.sh", r"snapshot-update\.sh"), ("negative control: zzq-no-such-9.sh", r"zzq-no-such-9\.sh")):
    for n, (a, b) in W.items():
        d = []; err = 0; unp = 0
        for i, (t, cmd) in uses.items():
            if not (a < t <= b) or not re.search(pat, cmd): continue
            if i not in res: unp += 1; continue
            if res[i][1]: err += 1; continue
            d.append(res[i][0] - t)
        if d:
            print(f"{name:40} s{n}: calls {len(d)} (is_error {err}, unpaired {unp}); total {sum(d)/60:.1f} min, median {statistics.median(d):.1f} s, p90 {sorted(d)[int(.9*len(d))-1 if len(d)>1 else 0]:.1f} s, max {max(d):.0f} s")
        else:
            print(f"{name:40} s{n}: calls 0 (is_error {err}, unpaired {unp})")
