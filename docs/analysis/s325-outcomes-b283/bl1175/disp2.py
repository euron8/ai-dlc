"""8a/8f second pass: classify every executed Agent/Task call in the s325 window (paired by id, is_error dropped) by
caller, step window, role line and Brief: path shape; party seats are those whose Brief: path or prompt names a
party brief/seat (party-briefs / party-mode/s325). Prints the error texts too. Usage: python3 -I disp2.py"""
import json, glob, os, re, collections, datetime as dt
D = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
def ts(s): return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
LOt, HIt = ts("2026-11-29T22:01:02.570Z"), ts("2026-12-04T20:40:00Z")
WIN = [("carry-over-evaluation", "2026-12-01T02:32:00Z", "2026-12-01T05:28:00Z"),
       ("requirements", "2026-12-01T05:46:00Z", "2026-12-02T09:05:00Z"),
       ("architecture", "2026-12-02T09:05:00Z", "2026-12-03T03:09:00Z"),
       ("stories-test-strategy", "2026-12-03T04:29:00Z", "2026-12-04T20:35:00Z")]
WIN = [(n, ts(a), ts(b)) for n, a, b in WIN]
def step_of(t):
    for n, a, b in WIN:
        if a <= t < b: return n
    return "outside-planning"
uses, results = {}, {}
for f in glob.glob(D + "/**/*.jsonl", recursive=True):
    nested = "/subagents/" in f
    for line in open(f, errors="replace"):
        if '"tool_use"' not in line and '"tool_result"' not in line: continue
        try: r = json.loads(line)
        except Exception: continue
        t = r.get("timestamp")
        if not t: continue
        x = ts(t)
        if not (LOt < x <= HIt): continue
        c = (r.get("message") or {}).get("content")
        if not isinstance(c, list): continue
        for b in c:
            if not isinstance(b, dict): continue
            if b.get("type") == "tool_use" and b.get("name") in ("Agent", "Task"):
                uses[b.get("id")] = (nested, x, b.get("input") or {})
            elif b.get("type") == "tool_result":
                cc = b.get("content")
                txt = cc if isinstance(cc, str) else " ".join(i.get("text", "") for i in (cc or []) if isinstance(i, dict))
                results[b.get("tool_use_id")] = (bool(b.get("is_error")), txt)
def shape(p):
    m = re.search(r"(?m)^Brief:\s*(\S+)", p)
    if m:
        b = re.sub(r"\d+", "<n>", m.group(1))
        b = re.sub(r"s<n>/", "s325/", b)
        return "Brief:" + b
    m = re.search(r"party-mode/s325/[a-z-]+-(?:\d+|cross(?:-\d+)?)\.md", p)
    if m: return "seatfile-in-prompt"
    return "head:" + re.sub(r"\d+", "<n>", p[:70].replace("\n", " "))
tab = collections.Counter(); errs = []
for i, (nested, x, inp) in uses.items():
    if i not in results: tab[(step_of(x), "nested" if nested else "lead", "UNPAIRED", "", "")] += 1; continue
    err, txt = results[i]
    p = inp.get("prompt", "") or ""
    rl = re.search(r"(?m)^role:\s*(\S+)", p)
    role = rl.group(1) if rl else "-"
    if err:
        errs.append((step_of(x), "nested" if nested else "lead", role, inp.get("subagent_type", ""), txt[:260].replace("\n", " ")))
        continue
    tab[(step_of(x), "nested" if nested else "lead", role, inp.get("subagent_type", "") or "-", shape(p))] += 1
for k in sorted(tab): print(tab[k], "|", " | ".join(k))
print("\n== is_error results", len(errs))
for e in sorted(errs): print("  ", " | ".join(e))
