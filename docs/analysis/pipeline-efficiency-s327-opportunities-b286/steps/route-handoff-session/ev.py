#!/usr/bin/env python3 -I
"""Pass 1: per lead session of sprints 321-324 (units.jsonl kind=lead), write a compact event stream.
Input: out.efQCR6/units.jsonl (sprint+skills per session), graph lead transcripts (read only).
Output: ev.jsonl in this directory: one line per session {sess,sprint,skills,first,events:[...]}.
event = [t_epoch, kind, name, arg, result_bytes, is_error]
 kind: tu (tool_use; arg = file_path or command[:300] or description), cb (compact_boundary; arg=postTokens), cs (compact summary),
 hu (human user text, arg first 80 chars), sh (Stop hook feedback, arg first 60), tn (task notification)"""
import json, glob, sys
from datetime import datetime
O = '/private/tmp/claude-501/s/993211726063/scratchpad/out/'
D = '/private/tmp/claude-501/s/993211726063/scratchpad/route-handoff.Ri0965/'
R = '/Users/n8/.claude/projects/-Users-n8-git-graph/'
T = lambda s: datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
U = [json.loads(l) for l in open(O + 'units.jsonl')]
seen = {}
for u in U:
    if u['kind'] == 'lead' and u['sprint'] in (324, 325, 326, 327):
        if u['sess'].startswith('fb59fa3a'): u['skills'] = dict(u['skills'], **{'ai-dlc': 1})
        seen[u['sess']] = u
out = open(D + 'ev.jsonl', 'w')
n = 0
for sid, u in seen.items():
    fs = glob.glob(R + sid + '.jsonl')
    if not fs:
        print('MISSING', sid); continue
    ev = []; pend = {}
    for l in open(fs[0]):
        try: r = json.loads(l)
        except Exception: continue
        ts = r.get('timestamp')
        if not ts: continue
        t = T(ts)
        if r.get('subtype') == 'compact_boundary':
            ev.append([t, 'cb', '', str((r.get('compactMetadata') or {}).get('postTokens')), 0, 0]); continue
        a = r.get('attachment')
        if r.get('type') == 'attachment' and isinstance(a, dict) and a.get('type') == 'queued_command' and (a.get('origin') or {}).get('kind') == 'human' and isinstance(a.get('prompt'), str):
            s = a['prompt']
            if not s.startswith('Stop hook feedback:') and not s.startswith('<task-notif'): ev.append([t, 'hu', '', s[:80], len(s), 0])
            continue
        m = r.get('message', {}); c = m.get('content') if isinstance(m, dict) else None
        if r.get('isCompactSummary'):
            ev.append([t, 'cs', '', '', 0, 0]); continue
        if isinstance(c, str):
            if r.get('type') == 'user':
                if c.startswith('Stop hook feedback:'):
                    ev.append([t, 'sh', '', c[:80], len(c), 0])
                elif c.startswith('<task-notif'):
                    ev.append([t, 'tn', '', c[:60], len(c), 0])
                else:
                    ev.append([t, 'hu', '', c[:80], len(c), 0])
            continue
        if not isinstance(c, list): continue
        for b in c:
            ty = b.get('type')
            if ty == 'tool_use' or (ty == 'server_tool_use'):
                i = b.get('input', {})
                arg = i.get('file_path') or i.get('command') or i.get('description') or i.get('query') or i.get('path') or ''
                arg = str(arg)[:1500 if b['name']=='Bash' else 300]
                if b['name'] == 'Read':
                    arg = i.get('file_path', '') + ('@%s+%s' % (i.get('offset'), i.get('limit')) if i.get('offset') is not None or i.get('limit') else '')
                if b['name'] in ('ctx_execute', 'mcp__plugin_context-mode_context-mode__ctx_execute'):
                    arg = (i.get('file') or '') + '|' + str(i.get('code', ''))[:240]
                ev.append([t, 'tu', b['name'], arg, 0, 0]); pend[b['id']] = len(ev) - 1
            elif ty in ('tool_result', 'advisor_tool_result'):
                k = pend.get(b.get('tool_use_id'))
                cc = b.get('content')
                nb = len(json.dumps(cc)) if cc is not None else 0
                if k is not None:
                    ev[k][4] = nb; ev[k][5] = 1 if b.get('is_error') else 0
                    ev[k].append(t)
            elif ty == 'text' and r.get('type') == 'user':
                s = b.get('text', '')
                if s.startswith('Stop hook feedback:'): ev.append([t, 'sh', '', s[:80], len(s), 0])
                elif s.startswith('<task-notif'): ev.append([t, 'tn', '', s[:60], len(s), 0])
                else: ev.append([t, 'hu', '', s[:80], len(s), 0])
    out.write(json.dumps(dict(sess=sid, sprint=u['sprint'], skills=u['skills'], first=u['first'], last=u['last'], events=ev)) + '\n'); n += 1
print('sessions', n, 'of', len(seen))
