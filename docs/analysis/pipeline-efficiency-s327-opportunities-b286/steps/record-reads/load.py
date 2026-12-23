import json, re, glob, collections, pickle, os, sys, datetime as dt
D = os.path.dirname(os.path.abspath(__file__))
P = '/Users/n8/.claude/projects/-Users-n8-git-graph/'
END = '2026-12-23T06:00:00'
SES = ['fb59fa3a', '4eb4a9a3', '3616ea71', '41f7cec6', 'e295338f']
SC = re.compile(r"scripts/ai-dlc/([\w.-]+?)\.sh")
ses = {}
for s in SES:
    f = glob.glob(P + s + '*.jsonl')[0]
    ev = []; res = {}; seen = set()
    for l in open(f):
        e = json.loads(l)
        ts = e.get('timestamp') or ''
        if ts > END: continue
        if e.get('isSidechain'): continue
        u = e.get('uuid')
        if u and u in seen: continue
        if u: seen.add(u)
        ty = e.get('type'); m = e.get('message') or {}
        c = m.get('content')
        if ty == 'system' and 'compact' in str(e.get('subtype')):
            ev.append(('cb', ts, None)); continue
        if e.get('isCompactSummary'):
            ev.append(('cs', ts, None)); continue
        if ty == 'assistant' and isinstance(c, list):
            for x in c:
                if x.get('type') == 'tool_use':
                    ev.append(('tu', ts, dict(id=x['id'], n=x['name'], a=x.get('input') or {}, mid=m.get('id'))))
        elif ty == 'user' and isinstance(c, list):
            for x in c:
                if x.get('type') == 'tool_result':
                    t = x.get('content')
                    if isinstance(t, list): t = '\n'.join(y.get('text', '') for y in t if isinstance(y, dict))
                    res[x['tool_use_id']] = (str(t or ''), bool(x.get('is_error')))
                    ev.append(('tr', ts, x['tool_use_id']))
    ses[s] = (ev, res)
pickle.dump(ses, open(D + '/ses.pkl', 'wb'))

# classify.py kind(), verbatim order
def script(n, a):
    if n != 'Bash': return None
    f = SC.findall(a.get('command', ''))
    return f[0] if f else None
def kind(n, a):
    fp = str(a.get("file_path") or a.get("path") or a.get("file") or "")
    cmd = str(a.get("command") or a.get("code") or a.get("queries") or "")
    blob = fp + " " + cmd
    sc = script(n, a)
    if "pipeline-paused.flag" in blob: return "d2"
    if "postcompact-digest" in blob: return "f"
    if fp.endswith(".output") or re.search(r"/private/tmp/claude-\d+/.*\.output", blob): return "b"
    if n == "Agent" or n == "SendMessage": return "a"
    if sc in ("gen-round-briefs", "render-brief", "partition-subject", "partition-document", "strategy-rows"): return "a"
    if sc in ("wait-for-deliverable",) or n in ("Monitor", "ListAgents") or re.match(r"\s*sleep\b", cmd): return "w"
    if n == "TaskStop": return "w"
    if n == "AskUserQuestion": return "g"
    if "mcp__advisor" in n: return "v"
    if "push-candidate" in blob or "pipeline-improvement" in blob or "ai-dlc-push" in blob: return "i"
    if sc == "snapshot-update" or "pipeline-snapshot" in blob or re.search(r"changelog|escalation|handoff\.md|conversation-log|decision", fp, re.I) or sc in ("requirements-bookkeeping", "sprint-status", "rotate-snapshot-archive", "architecture-prenonce"): return "d"
    if n in ("Bash",) and re.search(r"^\s*date\b", cmd) and len(cmd) < 120: return "d"
    if sc in ("join-remediator-shards", "merge-adversarial-shards", "verdict", "adversarial-verdict", "extract-findings", "content-seal", "architecture-close", "gate-run", "gate-checkpoint", "gate-slice", "handoff-run", "era-token") or (sc or "").startswith("validate-") or sc in ("check-owed-derivations", "resolve-cited-paths", "strategy-self-check"): return "c"
    if re.search(r"changelog|escalation", blob, re.I) and n in ("Edit", "Write"): return "d"
    if n in ("Edit", "Write"):
        if re.search(r"brief|dispatch", fp, re.I): return "a"
        if "/memory/" in fp: return "i"
        if re.search(r"/scripts/|/\.claude/|validate|hook", fp): return "i"
        return "h"
    if re.search(r"scripts/ai-dlc/|\.claude/(hooks|skills|schemas|rules|settings)|steps/[\w-]+\.md", blob):
        if re.search(r"steps/[\w-]+\.md|SKILL\.md", blob) and not re.search(r"scripts/ai-dlc|hooks", blob): return "r"
        return "i"
    if re.search(r"SKILL\.md|roles/|postcompact-digest|/rules/|_gate-procedures", blob): return "r"
    if re.search(r"_bmad-output|docs/|SPEC|prd|architecture|stor|review|repair|adversar", blob, re.I):
        if re.search(r"brief", fp, re.I): return "a"
        return "b"
    if n == "Bash" and re.search(r"^\s*(cd [^;&|]+(&&|;)\s*)?git\b", cmd): return "j"
    if "ctx_search" in n or n == "ToolSearch": return "f"
    return "z"
def sub(a):
    c = str(a.get("command") or a.get("code") or a.get("file_path") or a.get("queries") or "")
    if re.search(r"adversar|repair|resolution|party|elicit", c): return "rec"
    if re.search(r"rounds/|shards/", c): return "list"
    return None
def denied(res, i):
    if i not in res: return True
    return res[i][1]
