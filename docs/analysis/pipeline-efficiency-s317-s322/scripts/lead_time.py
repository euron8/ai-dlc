"""Where the lead's ACTIVE wall clock goes: model generation against tool execution, per sprint.

Walks every lead transcript in record order. Each inter-record interval of <= 300 s (the same
"active" bound extract.py uses) is charged by the record that CLOSES it:
  model          the closing record is an assistant record, OR the previous record is the harness's
                 api-request record: the lead was waiting on its own model. (The first record
                 written when a response arrives is often an attachment, not the assistant record;
                 without the api-request rule that generation time reads as harness time.)
  tool:<family>  the closing record is a tool_result: the lead was blocked on that tool call
                 (Bash is split by the bash_by_sprint.py command family; other tools by name)
  wake           the closing record is a user record that is not a tool_result (a task
                 notification, a hook prompt, a human prompt)
  idle-wait      the PREVIOUS record is the harness's end-of-turn marker (system/turn_duration): the
                 lead's turn had ended and it sat idle until something woke it. Under 300 s this is
                 inside extract.py's "active" column, but it is time spent waiting on subagents.
  harness:<type> any other non-assistant, non-user record (queue-operation, attachment, ...)
Also prints, per sprint: assistant API calls (unique message.id), output tokens, and the mean
model seconds per call, so "fewer lead calls" can be priced in hours.

usage: LEAD_TIME_EDGES=<OUT>/edges.tsv python3 -I lead_time.py [TOP]
       (honours $EXTRACT_ROOT, $EXTRACT_WIN_END, $LEAD_TIME_MONOTONE, $LEAD_TIME_EDGES)

LEAD_TIME_EDGES (BL-1265 item 16): the sprint edges are read from an extraction's edges.tsv (extract.py with
EXTRACT_EDGES=derived writes <OUT>/edges.tsv; take it from the same EXTRACT_WIN_END), compared as instants the way
extract.py's sprint_of() compares them: a record is in sprint n when it is before n's edge, and an edge whose rule is
active-lead-last or gap keeps that lead's own last record in sprint n (the edge plus 1 ms, as derive_edges() sets it). A
record after the last edge (the open sprint's 2099 sentinel) is in no sprint. Unset, the hand EDGES list is read from
extract.py by AST, as before (stdout byte-for-byte as before), and one stderr line says that list is stale from s324 on
(it ends at the 2099 sentinel after s323, so its s324 row runs to 2099). LEAD_TIME_EDGES=0 reads the hand list with no
warning.
"""
import ast, collections, datetime as dt, glob, json, os, re, sys
HERE = os.path.dirname(os.path.abspath(__file__))
EX = os.path.join(HERE, "..", "..", "pipeline-efficiency-s317-s320", "scripts", "extract.py")
EDGES_SRC = os.environ.get("LEAD_TIME_EDGES")
if not EDGES_SRC:
    print("lead_time.py: hand EDGES list in use; it is stale from s324 on (its s324 row runs to 2099); "
          "set LEAD_TIME_EDGES=<OUT>/edges.tsv for derived edges", file=sys.stderr)
    EDGES_SRC = "0"
EDGES = None if EDGES_SRC != "0" else next(ast.literal_eval(n.value) for n in ast.parse(open(EX).read()).body
                                           if isinstance(n, ast.Assign) and getattr(n.targets[0], "id", None) == "EDGES")
EDGE_CMP = None
if EDGES is None:
    EDGE_CMP = []
    for ln in open(EDGES_SRC).read().splitlines()[1:]:
        f = ln.split("\t")
        if len(f) < 4: continue
        x = dt.datetime.fromisoformat(f[1].replace("Z", "+00:00")).timestamp()
        EDGE_CMP.append((x + 0.001 if f[3] in ("active-lead-last", "gap") else x, int(f[0])))
    if not EDGE_CMP: print(f"lead_time.py: no edge rows in {EDGES_SRC}", file=sys.stderr); sys.exit(2)
ROOT = os.environ.get("EXTRACT_ROOT") or os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
WIN_START = "2026-10-05T14:00:00Z"
WIN_END = os.environ.get("EXTRACT_WIN_END") or "2099"
# The interval is measured on a MONOTONE clock, as extract.py does (EXTRACT_MONOTONE_SEGS): an out-of-order record
# charges 0 and does not move the clock back. This is the DEFAULT. LEAD_TIME_MONOTONE=0 selects the old clock (last =
# this record) so a committed pre-BL-1174 output can be reproduced byte for byte. The old clock overstates: it counts
# one pause once per replayed record stamped before it.
MONOTONE = os.environ.get("LEAD_TIME_MONOTONE") != "0"
TOP = int(sys.argv[1]) if len(sys.argv) > 1 else 14
FAM = re.compile(r"(?:pytest|npm (?:run )?\w+|npx \w+|[\w.-]+\.sh|git (?:push|fetch|merge|pull|rebase|commit|log|diff|status|worktree)|cargo \w+|python3? -m \w+|sleep|until|while)")

def T(s): return dt.datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp()
def sprint_of(t):
    if EDGE_CMP is not None:
        x = T(t)
        for e, n in EDGE_CMP:
            if x < e: return n
        return None
    for e, n in EDGES:
        if t < e: return n

sec = collections.defaultdict(collections.Counter); cnt = collections.defaultdict(collections.Counter)
mids = collections.defaultdict(set); outtok = collections.Counter(); files = 0; ends = collections.Counter()
for p in glob.glob(ROOT + "/*.jsonl"):
    files += 1; last = None; names = {}; seen_out = {}; prev_end = False; prev_api = False
    for l in open(p, errors="replace"):
        try: r = json.loads(l)
        except Exception: continue
        t = r.get("timestamp")
        if not t or t < WIN_START or t > WIN_END or r.get("isSidechain"): continue
        s = sprint_of(t); now = T(t); typ = r.get("type"); key = "harness:" + str(typ)
        msg = r.get("message") if isinstance(r.get("message"), dict) else {}
        if typ == "assistant":
            key = "model"
            mid = msg.get("id")
            if mid:
                mids[s].add(mid); seen_out[mid] = (s, (msg.get("usage") or {}).get("output_tokens", 0))
            for c in msg.get("content") or []:
                if isinstance(c, dict) and c.get("type") == "tool_use":
                    n = c.get("name") or "?"
                    if n == "Bash":
                        cmd = (c.get("input") or {}).get("command", "") or ""
                        m = FAM.findall(cmd)
                        n = "Bash:" + re.sub(r"^.*/", "", m[0] if m else (cmd.split()[0] if cmd.split() else "?"))
                    names[c.get("id")] = n
        elif typ == "user":
            c = msg.get("content"); key = "wake"
            if isinstance(c, list):
                for x in c:
                    if isinstance(x, dict) and x.get("type") == "tool_result":
                        key = "tool:" + names.get(x.get("tool_use_id"), "?"); break
        if prev_api and not key.startswith("tool:"): key = "model"
        if prev_end: key = "idle-wait"
        if last is not None and 0 <= now - last <= 300:
            sec[s][key] += now - last; cnt[s][key] += 1
        last = max(last, now) if (MONOTONE and last is not None) else now; prev_api = (typ == "api-request"); prev_end = (typ == "system" and r.get("subtype") == "turn_duration"); ends[s] += prev_end
    for mid, (s, o) in seen_out.items(): outtok[s] += o
print(f"root {ROOT}; lead transcripts {files}; window {WIN_START} .. {WIN_END}")
for s in sorted(k for k in sec if k):
    tot = sum(sec[s].values()); model = sec[s]["model"]; tools = sum(v for k, v in sec[s].items() if k.startswith("tool:"))
    calls = len(mids[s])
    print(f"s{s}: active {tot/3600:.1f} h = model {model/3600:.1f} h ({100*model/tot:.0f}%) + tool {tools/3600:.1f} h ({100*tools/tot:.0f}%) "
          f"+ idle-wait {sec[s]['idle-wait']/3600:.1f} h ({100*sec[s]['idle-wait']/tot:.0f}%, {ends[s]} turn ends) + wake {sec[s]['wake']/3600:.1f} h "
          f"+ harness {sum(v for k, v in sec[s].items() if k.startswith('harness:'))/3600:.1f} h | API calls {calls}, output {outtok[s]/1e6:.1f}M tok, "
          f"model s/call {model/max(1,calls):.1f}, output tok/call {outtok[s]/max(1,calls):.0f}")
    for k, v in sec[s].most_common(TOP):
        print(f"   {k[:46]:46} {cnt[s][k]:6d} intervals {v/3600:6.2f} h {v/max(1,cnt[s][k]):6.1f} s each")
