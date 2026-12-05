"""BL-974 clause 2: classify each lead join/merge REFUSED line (rows.jsonl from join_refusals_lead_s325.py) and, for a
FORMAT line naming a part, find the writer's own per-part check (--mark MARKED / --check-part / --check-shard) on that
part before the refusal, in every graph subagent transcript (tool_use paired with tool_result by id; is_error results
kept only to read a refusal, a MARKED result is never is_error).
usage: python3 -I classify.py rows.jsonl s323 s325
"""
import glob, json, os, re, sys
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
SPRINTS = sys.argv[2:]
FORMAT = [r"no advisor: line", r"no derivations: line", r"has no '[a-z_ -]+:?' field", r"declares a verdict",
          r"skill:", r"verdict:", r"edit: line", r"disposition", r"derivation", r"artifact_sha", r"findings",
          r"provenance", r"names no <seat-file>", r"not replayed", r"seat-complete", r"header"]
CROSS = [r"cited by more than one", r"cites files written by more than one agent", r"is not an alias",
         r"written by more than one agent", r"outside the derived set", r"disagrees with another shard",
         r"which no dispatched agent wrote", r"cited by no shard record", r"no role-bound row", r"is cited by"]
HARNESS = [r"meta file names dispatch", r"changed after its last sealed write", r"already exists; a join never overwrites",
           r"did not assemble"]
INVOC = [r"unknown argument", r"usage:", r"must be a sprint number", r"two modes", r"lane round's record",
         r"is not a directory", r"names only part tokens", r"no line matches", r"more than one line matches"]
SNAP = r"the ops are:|no line matches; pass a substring|more than one line matches; name it exactly|--row-add: the shape"
def invokes_join(cmd):
    # a segment (split on ; && || | newline) whose first word, after VAR=value words and an optional `bash`, is the script
    for seg in re.split(r"\n|;|&&|\|\||\|", cmd):
        w = seg.split()
        while w and re.match(r"^[A-Za-z_][A-Za-z0-9_]*=", w[0]): w = w[1:]
        if w and w[0] == "bash": w = w[1:]
        if w and re.search(r"(join-remediator-shards|merge-adversarial-shards)\.sh$", w[0]): return True
    return False
def klass(line, cmd):
    if re.search(SNAP, line): return "NOT-A-JOIN-CALL"
    if not invokes_join(cmd): return "NOT-A-JOIN-CALL"
    for k, pats in (("LEAD-INVOCATION", INVOC), ("HARNESS/LEDGER", HARNESS), ("CROSS-PART", CROSS), ("FORMAT", FORMAT)):
        if any(re.search(p, line) for p in pats): return k
    return "UNCLASSIFIED"
# index every subagent per-part check
checks = []  # (t, agent, kind, path, ok, text)
for p in glob.glob(ROOT + "/*/subagents/agent-*.jsonl"):
    ag = os.path.basename(p)[6:-6]; uses = {}
    for l in open(p, errors="replace"):
        if "--mark" not in l and "--check-part" not in l and "--check-shard" not in l and "tool_result" not in l: continue
        try: r = json.loads(l)
        except Exception: continue
        c = (r.get("message") or {}).get("content")
        if not isinstance(c, list): continue
        for x in c:
            if not isinstance(x, dict): continue
            if x.get("type") == "tool_use" and x.get("name") == "Bash":
                cmd = (x.get("input") or {}).get("command", "")
                if re.search(r"--mark\b|--check-part|--check-shard", cmd): uses[x["id"]] = (r.get("timestamp") or "", cmd)
            elif x.get("type") == "tool_result" and x.get("tool_use_id") in uses:
                t, cmd = uses.pop(x["tool_use_id"]); cc = x.get("content"); cc = cc if isinstance(cc, str) else json.dumps(cc)
                rt = r.get("timestamp") or t
                for m in re.finditer(r"MARKED (\S+\.md)", cc): checks.append((rt, ag, "MARKED", m.group(1), True, ""))
                for kind in ("--check-part", "--check-shard"):
                    if kind in cmd:
                        for m in re.finditer(r"(\S+/shards/\S+\.md)", cmd):
                            ok = "REFUSED" not in cc and not x.get("is_error")
                            checks.append((rt, ag, kind, m.group(1), ok, cc[:200].replace("\n", " ")))
def writer_check(base, tref, since, dirhint, sprint):
    best = None
    for (t, ag, kind, path, ok, txt) in checks:
        if not path.endswith("/" + base) or t >= tref: continue
        if since and t < since: continue
        if not since and t < tref[:10]: continue
        if "/%s/shards/" % sprint not in path: continue
        if dirhint and dirhint not in path: continue
        if best is None or t > best[0]: best = (t, ag, kind, path, ok, txt)
    return best
for l in open(sys.argv[1]):
    r = json.loads(l)
    if r["sprint"] not in SPRINTS: continue
    cmd = r["cmd"]; sm = re.search(r"--since\s+\"?([0-9T:Z-]+)", cmd); since = sm.group(1) if sm else ""
    dm = re.search(r"shards/([A-Za-z0-9_-]+)", cmd); dirhint = ("shards/" + dm.group(1) + "/") if dm else ""
    for line in re.findall(r"REFUSED:[^\n]*", r["result"]):
        k = klass(line, cmd); extra = ""
        if k in ("FORMAT", "CROSS-PART"):
            pm = re.match(r"REFUSED: (?:\S*/)?([A-Za-z0-9_.-]+\.md)[: ]", line)
            if pm and re.match(r"^(\d+|cross(-\d+)?|lane-\d+|fan-?in)\.md$", pm.group(1)):
                b = writer_check(pm.group(1), r["t"], since, dirhint, r["sprint"])
                extra = " | part=%s own-check=%s" % (pm.group(1), ("%s %s %s %s ok=%s" % b[:5]) if b else "NONE-FOUND")
                if k == "FORMAT" and b and b[4]: k = "FORMAT*CLAUSE2"
            else:
                extra = " | names no part file (record-level)"
        print("%s %s %s %-16s %s%s" % (r["sprint"], r["t"], r["session"][:8], k, line[:150], extra))
