"""Population for BL-974 clause 2: executed `wait-for-deliverable.sh --mark` calls (not --mark-repair) in graph subagent
transcripts, tool_use paired with tool_result by id, hook-denied results dropped, on a path
planning-artifacts/s<N>/shards/<dir>/<file>.md, N in argv. Kind: term-5 part (dir contains 'repair') or adversary shard
(other dirs, excluding *-adjudicate-*). Step: from the dir's leading token. Counts calls and MARKED results; and distinct
parts MARKED.
usage: python3 -I mark_population.py 323 325"""
import collections, glob, json, os, re, sys
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
SPR = set(sys.argv[1:])
PATH = re.compile(r"planning-artifacts/s(\d+)/shards/([^/\s'\"]+)/([^/\s'\"]+\.md)")
def step(d):
    d = d.lower()
    for k, v in (("requirements", "requirements"), ("prd", "requirements"), ("architecture", "architecture"),
                 ("coe", "carry-over-evaluation"), ("carry-over", "carry-over-evaluation"), ("stories", "stories"),
                 ("test-strategy", "test-strategy"), ("spine", "other")):
        if d.startswith(k): return v
    return "other:" + d
calls = collections.Counter(); marked = collections.Counter(); parts = collections.defaultdict(set)
for p in glob.glob(ROOT + "/*/subagents/agent-*.jsonl"):
    uses = {}
    for l in open(p, errors="replace"):
        if "--mark" not in l and "tool_result" not in l: continue
        try: r = json.loads(l)
        except Exception: continue
        c = (r.get("message") or {}).get("content")
        if not isinstance(c, list): continue
        for x in c:
            if not isinstance(x, dict): continue
            if x.get("type") == "tool_use" and x.get("name") == "Bash":
                cmd = (x.get("input") or {}).get("command", "")
                m = re.search(r"wait-for-deliverable\.sh\s+--mark\s+(\S+)", cmd)
                if m:
                    pm = PATH.search(m.group(1))
                    if pm and pm.group(1) in SPR and "-adjudicate-" not in pm.group(2): uses[x["id"]] = pm.groups()
            elif x.get("type") == "tool_result" and x.get("tool_use_id") in uses:
                n, d, f = uses.pop(x["tool_use_id"]); cc = x.get("content"); cc = cc if isinstance(cc, str) else json.dumps(cc)
                if cc.startswith("PreToolUse") or "hook error" in cc[:60]: continue
                kind = "term5-part" if "repair" in d else "adversary-shard"
                k = ("s" + n, step(d), kind); calls[k] += 1
                if "MARKED " in cc: marked[k] += 1; parts[k].add(d + "/" + f)
tot = collections.Counter()
for k in sorted(calls):
    print("%s %-22s %-16s calls %4d MARKED %4d distinct-parts-MARKED %4d" % (k + (calls[k], marked[k], len(parts[k]))))
    for key in (k[0], k[0] + " " + ("req+arch" if k[1] in ("requirements", "architecture") else "rest")):
        tot[(key, "calls")] += calls[k]; tot[(key, "MARKED")] += marked[k]; tot[(key, "parts")] += len(parts[k])
for k in sorted(tot): print("TOTAL", k, tot[k])
