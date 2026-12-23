"""Subagent and lead advisor consults and their consult-outcome lines, per sprint and per seat.

Usage: consults.py <OUT> [sprints]
  OUT      an extract.py output directory; its edges.tsv assigns each consult to a sprint
  sprints  comma list, default every sprint edges.tsv names

It reads the same corpus root as extract.py ($EXTRACT_ROOT, else ~/.claude/projects/-Users-n8-git-graph),
honours $EXTRACT_WIN_START (default 2026-09-26T00:35:00Z, as cap_rejections.py) and $EXTRACT_WIN_END: a record outside them is dropped.
SUBAGENT transcripts (*/subagents/*.jsonl): the seat is the subagent's `agentType` from its .meta.json,
`unknown` when there is none. LEAD transcripts (*.jsonl at the root), seat `lead`, behind $CONSULTS_LEAD
(on by default; 0 reads subagents only and prints the output from before the switch). A lead transcript
carries a subagent's final text as an Agent result, a `tool_result` block, and a line is read only from an
assistant TEXT block, so no Agent result is scanned and no line is counted twice.

  consult   a `server_tool_use` block named `advisor` (the `adv_attempt` test of
            core/hooks/ai-dlc-advisor-detect.sh) or a `tool_use` block named `mcp__advisor__consult`
            (its `adv_consult`), deduplicated by block id; its sprint is that of its record's timestamp
  success   its result: an `advisor_tool_result` whose content is not an error (no `error_code`,
            type not `advisor_tool_result_error`), or a `tool_result` for an mcp consult with no `is_error`
  error     the other results; printed on their own, and outside the coverage denominator
  line      a `consult-outcome: <class>` at column 0 of an assistant TEXT block (never thinking, never a
            tool input such as SendMessage), after a success result and before the next consult in the
            same transcript, in the same or a later message; the first such block per success is counted
  coverage  successes with a line / successes

The class is the agent's own report of what the advice did. It is a self-report, not a catch value.
"""
import collections, datetime as dt, glob, json, os, re, sys

if len(sys.argv) < 2:
    sys.exit("usage: consults.py <OUT> [sprints]")
OUT = sys.argv[1]
ROOT = os.environ.get("EXTRACT_ROOT") or os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
WIN_START = os.environ.get("EXTRACT_WIN_START") or "2026-09-26T00:35:00Z"
WIN_END = os.environ.get("EXTRACT_WIN_END") or None
LEAD = os.environ.get("CONSULTS_LEAD") != "0"
CLASSES = ("caught", "adjusted", "confirmed", "ignored")
LINE = re.compile(r"^consult-outcome: (caught|adjusted|confirmed|ignored)\b", re.M)

def ts(s):
    return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
START_TS = ts(WIN_START)
END_TS = ts(WIN_END) if WIN_END else None

EDGES = []
for row in open(os.path.join(OUT, "edges.tsv")):
    f = row.rstrip("\n").split("\t")
    if f[0] == "sprint": continue
    EDGES.append((ts(f[1]), int(f[0])))
if not EDGES: sys.exit("consults.py: %s/edges.tsv names no sprint" % OUT)
SPRINTS = tuple(int(x) for x in sys.argv[2].split(",")) if len(sys.argv) > 2 else tuple(n for _, n in EDGES)

def sprint_of(t):
    for e, n in EDGES:
        if t < e: return n

def is_err(content):
    return isinstance(content, dict) and (content.get("type") == "advisor_tool_result_error" or "error_code" in content)

# per (sprint, seat): consults, success, error, noresult, lined, per class; per seat-less sprint totals derive from these
K = collections.defaultdict(collections.Counter)
seen_consult = set(); seen_result = set(); nfiles = 0; nlead = 0; unattached = collections.Counter(); extra = 0
PATHS = [(p, None) for p in sorted(glob.glob(ROOT + "/*/subagents/*.jsonl"))]
if LEAD: PATHS += [(p, "lead") for p in sorted(glob.glob(ROOT + "/*.jsonl"))]
for p, seat in PATHS:
    if seat: nlead += 1
    else:
        nfiles += 1
        mp = p[:-6] + ".meta.json"
        try: seat = json.load(open(mp)).get("agentType") or "unknown"
        except Exception: seat = "unknown"
    consult = {}        # block id -> (sprint, seat, kind)
    open_c = None       # the success result's consult awaiting a line
    texts = set()
    for raw in open(p, errors="replace"):
        try: r = json.loads(raw)
        except Exception: continue
        t = r.get("timestamp") or ""
        if not t: continue
        tt = ts(t)
        if tt < START_TS or (END_TS is not None and tt > END_TS): continue
        m = r.get("message") or {}
        c = m.get("content")
        if not isinstance(c, list): continue
        for b in c:
            if not isinstance(b, dict): continue
            bt = b.get("type")
            if (bt == "server_tool_use" and b.get("name") == "advisor") or (bt == "tool_use" and b.get("name") == "mcp__advisor__consult"):
                open_c = None
                if b.get("id") in seen_consult: continue
                seen_consult.add(b.get("id"))
                consult[b.get("id")] = (sprint_of(tt), seat)
                K[consult[b.get("id")]]["consults"] += 1
            elif bt in ("advisor_tool_result", "tool_result") and b.get("tool_use_id") in consult:
                u = b.get("tool_use_id")
                if u in seen_result: continue
                seen_result.add(u)
                err = is_err(b.get("content")) if bt == "advisor_tool_result" else bool(b.get("is_error"))
                K[consult[u]]["error" if err else "success"] += 1
                open_c = None if err else consult[u]
            elif bt == "text" and r.get("type") == "assistant":
                key = (m.get("id"), b.get("text"))
                if key in texts: continue
                texts.add(key)
                hit = LINE.search(b.get("text") or "")
                if not hit: continue
                if open_c is None:
                    if consult: extra += 1
                    else: unattached[sprint_of(tt)] += 1
                    continue
                K[open_c]["lined"] += 1; K[open_c][hit.group(1)] += 1
                open_c = None

def share(a, b):
    return "%d/%d = %s" % (a, b, ("%.1f%%" % (100.0 * a / b)) if b else "n/a")

print("root %s; subagent transcripts %d;%s WIN_START %s; WIN_END %s; edges %s/edges.tsv" % (ROOT, nfiles, " lead transcripts %d;" % nlead if LEAD else "", WIN_START, WIN_END or "unbounded", OUT))
print("consult-outcome is a SELF-REPORT by the consulting agent, not a measured catch value.")
for n in SPRINTS:
    rows = {seat: v for (sp, seat), v in K.items() if sp == n}
    tot = collections.Counter()
    for v in rows.values(): tot.update(v)
    for label, v in [("ALL", tot)] + sorted(rows.items()):
        res = v["success"] + v["error"]
        print("s%d seat=%s consults %d success %d noresult %d lined %s %s" % (
            n, label, v["consults"], v["success"], v["consults"] - res, share(v["lined"], v["success"]),
            " ".join("%s %s" % (k, share(v[k], v["success"])) for k in CLASSES)))
        print("s%d seat=%s errors %d (outside the coverage denominator)" % (n, label, v["error"]))
print("lines with no open success result (after an error result, a repeat, or a second line): %d; in a transcript with no consult: %d" % (extra, sum(unattached.values())))
