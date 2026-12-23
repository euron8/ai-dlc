"""s327 requirements lead timeline: executed calls paired by id, active time (gaps <=300 s) by commit interval and by activity class."""
import json, glob, re, datetime as dt, collections, os, sys
D = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
S = ['fb59fa3a-bfff-46cd-9db0-6e11be2f6ddc', '4eb4a9a3-cb0d-4641-b4a5-d182c0e5b1d0', '3616ea71-5179-4970-8d44-9c96bdcbf744']
P = lambda s: dt.datetime.fromisoformat(s.replace('Z', '+00:00'))
lo, hi = P('2026-12-13T13:17:00Z'), P('2026-12-15T15:10:30Z')
commits = []
for l in open(os.path.dirname(__file__) + '/commits.txt'):
    h, t, s = l.split(' ', 2)
    commits.append((P(t), h, s.strip()[:70]))
events = []  # (ts, tool_use dict or None)
results = {}
for s in S:
    for l in open(f'{D}/{s}.jsonl'):
        d = json.loads(l)
        if 'timestamp' not in d or d.get('isSidechain'):
            continue
        ts = P(d['timestamp'])
        m = d.get('message') or {}
        c = m.get('content')
        uses = []
        if isinstance(c, list):
            for b in c:
                if b.get('type') == 'tool_use':
                    uses.append(b)
                if b.get('type') == 'tool_result':
                    txt = b.get('content')
                    if isinstance(txt, list):
                        txt = ' '.join(x.get('text', '') for x in txt if isinstance(x, dict))
                    results[b['tool_use_id']] = (bool(b.get('is_error')), str(txt)[:40000])
        if lo <= ts <= hi:
            events.append((ts, uses, s, d))
events.sort(key=lambda e: e[0])

def cls(name, inp):
    a = json.dumps(inp)
    f = inp.get('file_path', '') if isinstance(inp, dict) else ''
    if name == 'Agent' or name == 'TaskStop': return 'dispatch'
    if name == 'AskUserQuestion': return 'ask'
    if name == 'mcp__advisor__consult': return 'advisor'
    if re.search(r'pipeline-state-snapshot|snapshot\.md|session-handoff|handoff', a): return 'rec:snapshot/handoff'
    if re.search(r'escalation|CUT[_ ]|cut-record|cut record|--cycle-state|cycle.state|gated|D-S327|decision', a, re.I): return 'rec:escalation/CUT/cycle-state'
    if re.search(r'upstream|PC-S327|push-candidate|pending-push', a): return 'rec:upstream-candidate'
    if re.search(r'validate-|bookkeeping|verdict\.sh|precheck|seal|map|gen-round-briefs|partition|record-', a): return 'mech:validators/scripts'
    if re.search(r'\bgit (add|commit|status|diff|log|show)', a): return 'git'
    if re.search(r'brief|focus', a): return 'mech:briefs'
    if re.search(r'requirements-(adversarial|elicitation|party)|round|shard', a): return 'read/check:round records'
    if re.search(r'SPEC\.md|prd\.md|planning-artifacts/prd|memlog', a): return 'document:SPEC/PRD'
    if re.search(r'skills/ai-dlc|_gate-procedures|steps/', a): return 'engine reread'
    return 'other'

bound = [c[0] for c in commits]
import bisect
iv = collections.defaultdict(lambda: [0.0, 0, 0, collections.Counter()])  # active, calls, errors, class
C = collections.defaultdict(lambda: [0.0, 0])
prev = {}
pending = 0.0
for ts, uses, s, d in events:
    g = (ts - prev[s]).total_seconds() if s in prev else 0
    prev[s] = ts
    act = g if 0 <= g <= 300 else 0
    pending += act
    for u in uses:
        ok = u['id'] in results and not results[u['id']][0]
        k = cls(u['name'], u.get('input') or {})
        i = bisect.bisect_left(bound, ts)
        iv[i][0] += pending; iv[i][3][k] += pending
        C[k][0] += pending
        pending = 0.0
        if ok:
            iv[i][1] += 1; C[k][1] += 1
        else:
            iv[i][2] += 1
print('class: active_min executed_calls')
for k, v in sorted(C.items(), key=lambda x: -x[1][0]):
    print(f'  {k}: {v[0]/60:.1f} {v[1]}')
print('total active min', sum(v[0] for v in C.values()) / 60)
print('interval ending at commit: active_min ok_calls err | top classes | commit')
for i in sorted(iv):
    v = iv[i]
    c = commits[i] if i < len(commits) else (None, '-', 'after')
    print(f'{i+1:2} {v[0]/60:5.1f} {v[1]:4} {v[2]:3} | ' + ', '.join(f'{k.split(":")[-1][:14]} {x/60:.0f}' for k, x in v[3].most_common(3)) + f' | {c[1]} {c[2]}')
