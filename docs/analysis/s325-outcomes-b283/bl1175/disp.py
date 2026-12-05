"""8a/8f reading on s325: every Agent/Task call in graph's transcripts with a timestamp after the s324 edge and at or
before the pin, paired with its tool_result by id (unpaired and is_error calls are counted apart, never as executed).
Caller: a transcript under */subagents/* is nested, any other is a lead. Also scans Bash results for party-join seat
refusals and dispatch-guard deny text. Usage: python3 -I disp.py"""
import json, glob, os, re, collections, datetime as dt
D = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
LO, HI = "2026-11-29T22:01:02.570Z", "2026-12-04T20:40:00Z"
def ts(s): return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
LOt, HIt = ts(LO), ts(HI)
WIN = [("carry-over-evaluation", "2026-12-01T02:32:00Z", "2026-12-01T05:28:00Z"),
       ("requirements", "2026-12-01T05:46:00Z", "2026-12-02T09:05:00Z"),
       ("architecture", "2026-12-02T09:05:00Z", "2026-12-03T03:09:00Z"),
       ("stories-test-strategy", "2026-12-03T04:29:00Z", "2026-12-04T20:35:00Z")]
WIN = [(n, ts(a), ts(b)) for n, a, b in WIN]
def step_of(t):
    for n, a, b in WIN:
        if a <= t < b: return n
    return "outside-planning"
SEAT = re.compile(r"party-mode/s325/([a-z-]+?)-(architect|dev|pm|tea|sm|ux|cis|analyst|qa)-(\d+|cross(?:-\d+)?)\.md")
uses, results = {}, {}
bash_res = []
files = glob.glob(D + "/**/*.jsonl", recursive=True)
for f in files:
    nested = "/subagents/" in f
    try: fh = open(f, errors="replace")
    except OSError: continue
    for line in fh:
        if '"tool_use"' not in line and '"tool_result"' not in line: continue
        try: r = json.loads(line)
        except Exception: continue
        t = r.get("timestamp")
        if not t: continue
        x = ts(t)
        if not (LOt < x <= HIt): continue
        m = r.get("message") or {}
        c = m.get("content")
        if not isinstance(c, list): continue
        for b in c:
            if not isinstance(b, dict): continue
            if b.get("type") == "tool_use":
                uses[b.get("id")] = (f, nested, x, b.get("name"), b.get("input") or {}, r.get("isSidechain"))
            elif b.get("type") == "tool_result":
                cc = b.get("content")
                txt = cc if isinstance(cc, str) else " ".join(i.get("text", "") for i in (cc or []) if isinstance(i, dict))
                results[b.get("tool_use_id")] = (bool(b.get("is_error")), txt)
print("transcript files scanned:", len(files), " tool_use in window:", len(uses), " tool_result in window:", len(results))
cnt = collections.Counter(); seats = collections.Counter(); seat_ids = collections.defaultdict(set)
disp_types = collections.Counter(); denies = []; nested_by_step = collections.Counter(); nested_examples = collections.defaultdict(list)
for i, (f, nested, x, name, inp, side) in uses.items():
    if name not in ("Agent", "Task"):
        if name == "Bash" and i in results:
            bash_res.append((x, inp.get("command", ""), results[i][1]))
        continue
    st = step_of(x)
    caller = "nested" if nested else "lead"
    if i not in results: cnt[(st, caller, "unpaired")] += 1; continue
    err, txt = results[i]
    prompt = inp.get("prompt", "") or ""
    sat = inp.get("subagent_type", "") or ""
    rl = re.search(r"(?m)^role:\s*(\S+)", prompt)
    role = rl.group(1) if rl else ""
    if err:
        cnt[(st, caller, "error")] += 1
        if "dispatch guard" in txt: denies.append((caller, st, sat, role, txt[:300]))
        continue
    cnt[(st, caller, "executed")] += 1
    if "dispatcher" in (sat + " " + role).lower() or re.search(r"round-dispatcher", prompt[:400]):
        disp_types[(st, caller, sat, role)] += 1
    s = SEAT.search(prompt)
    if s:
        seats[(s.group(1), caller)] += 1
        seat_ids[(s.group(1), caller)].add(s.group(0))
    if nested:
        nested_by_step[(st, sat, role)] += 1
        if len(nested_examples[(st, sat, role)]) < 2: nested_examples[(st, sat, role)].append(prompt[:160].replace("\n", " | "))
print("\n== Agent/Task calls by step window, caller, outcome")
for k in sorted(cnt): print(" ", k, cnt[k])
print("\n== executed party seat dispatches (prompt names party-mode/s325/<step>-<role>-<n>.md): calls / distinct seat files")
for k in sorted(seats): print(" ", k, seats[k], len(seat_ids[k]))
print("\n== executed dispatches whose subagent_type/role/prompt head names a round-dispatcher")
for k in sorted(disp_types): print(" ", k, disp_types[k])
if not disp_types: print("  none")
print("\n== nested (subagent-issued) executed Agent/Task calls by step window, subagent_type, role")
for k in sorted(nested_by_step): print(" ", k, nested_by_step[k], nested_examples[k])
print("\n== dispatch-guard denies (is_error results carrying 'dispatch guard')", len(denies))
for d in denies: print(" ", d)
print("\n== Bash results in window:", len(bash_res))
pat = re.compile(r"REFUSED|SEAT-ROWS|SEAT-ROUND")
hits = collections.Counter(); ex = {}
for x, cmd, txt in bash_res:
    if "join-remediator-shards" in cmd or "gen-round-briefs" in cmd:
        for l in txt.splitlines():
            m2 = re.search(r"(REFUSED[^:]*|SEAT-ROWS: \S+(?: \S+)?|SEAT-ROUND\S*)", l)
            if m2:
                k = (step_of(x), m2.group(1)[:60]); hits[k] += 1; ex.setdefault(k, l[:200])
for k in sorted(hits): print(" ", k, hits[k], "|", ex[k])
if not hits: print("  no REFUSED/SEAT-ROWS/SEAT-ROUND line in a join-remediator-shards or gen-round-briefs result")
# controls in the same invocation
print("\n== controls")
print("  positive: Bash results whose command names join-remediator-shards:", sum(1 for _, c, _ in bash_res if "join-remediator-shards" in c))
print("  negative: Agent/Task prompts naming party-mode/s999/:", sum(1 for i, u in uses.items() if u[3] in ("Agent", "Task") and "party-mode/s999/" in (u[4].get("prompt") or "")))
