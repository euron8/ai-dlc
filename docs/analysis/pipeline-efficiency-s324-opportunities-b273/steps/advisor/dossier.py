#!/usr/bin/env python3 -I
"""Per compaction in the s324 window: population class, first ok advisor result, lead activity since compaction, next actions.
Out: dossiers.json (one row per compaction, 100), dossiers.txt (readable)."""
import json, glob, re
from datetime import datetime
R = '/Users/n8/.claude/projects/-Users-n8-git-graph/'
D = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/advisor324/'
W0 = '2026-11-20T04:17:36'; W1 = '2026-11-29T21:59:58'
ADV = ('advisor', 'mcp__advisor__consult'); GATE = ('Agent', 'Task', 'Write', 'Edit')
T = lambda s: datetime.fromisoformat(s.replace('Z', '+00:00'))
comps = json.load(open(D + 'comp.json'))
sess = sorted({c['sess'] for c in comps})
def sh(e, n=110):
    i = e.get('inp') or {}
    if e['name'] == 'Bash': s = i.get('command', '')
    elif e['name'] in ('Read', 'Write', 'Edit'): s = i.get('file_path', '').replace('/Users/n8/git/graph/', '') + (' off=%s lim=%s' % (i.get('offset'), i.get('limit')) if e['name'] == 'Read' else '')
    elif e['name'] == 'Agent': s = '%s | %s' % (i.get('subagent_type'), (i.get('description') or '')[:60])
    else: s = json.dumps(i)
    return e['name'] + ': ' + re.sub(r'\s+', ' ', s)[:n]
out = []
for sid in sess:
    f = glob.glob(R + sid + '*.jsonl')[0]
    ev = []
    for i, l in enumerate(open(f), 1):
        try: r = json.loads(l)
        except Exception: continue
        ts = r.get('timestamp')
        if r.get('subtype') == 'compact_boundary': ev.append(dict(ln=i, ts=ts, kind='COMPACT')); continue
        if r.get('type') not in ('user', 'assistant'): continue
        m = r.get('message', {}); c = m.get('content') if isinstance(m, dict) else None
        if not isinstance(c, list): continue
        for b in c:
            t = b.get('type')
            if t == 'text': ev.append(dict(ln=i, ts=ts, role=r['type'], kind='text', text=b['text']))
            elif t == 'thinking' and b.get('thinking'): ev.append(dict(ln=i, ts=ts, role='assistant', kind='think', text=b['thinking']))
            elif t in ('tool_use', 'server_tool_use'): ev.append(dict(ln=i, ts=ts, role='assistant', kind='use', name=b['name'], id=b['id'], inp=b.get('input')))
            elif t in ('tool_result', 'advisor_tool_result'):
                cc = b.get('content')
                if isinstance(cc, list): cc = '\n'.join(x.get('text', '') if isinstance(x, dict) else str(x) for x in cc)
                ev.append(dict(ln=i, ts=ts, role='user', kind='res', id=b.get('tool_use_id'), text=str(cc), err=b.get('is_error')))
    res = {e['id']: e for e in ev if e['kind'] == 'res'}
    cidx = [i for i, e in enumerate(ev) if e['kind'] == 'COMPACT']
    for k, ci in enumerate(cidx):
        if not (W0 <= ev[ci]['ts'][:19] <= W1): continue
        end = cidx[k + 1] if k + 1 < len(cidx) else len(ev)
        seg = ev[ci + 1:end]
        advs = []; first_ok = None; digs = 0; rden = 0
        for j, e in enumerate(seg):
            if e['kind'] != 'use': continue
            rs = res.get(e['id']); den = bool(rs and rs.get('err'))
            if e['name'] == 'Read' and 'postcompact-digest' in json.dumps(e['inp']): digs += 1
            if e['name'] in ADV:
                advs.append(dict(j=j, ln=e['ln'], ts=e['ts'], err=den, res_ln=rs['ln'] if rs else None, secs=(T(rs['ts']) - T(e['ts'])).total_seconds() if rs else None, text=rs['text'] if rs else None))
            if e['name'] in GATE and not den and first_ok is None: first_ok = dict(j=j, ln=e['ln'], name=e['name'])
        okadv = [a for a in advs if not a['err']]
        if first_ok is None: pop = 'no dispatch/write before next compaction' + (' (advisor called)' if okadv else ' (no advisor)')
        elif any(a['j'] < first_ok['j'] for a in okadv): pop = 'advisor before first dispatch/write'
        elif okadv: pop = 'dispatch/write first, advisor later'
        else: pop = 'dispatch/write, no advisor in segment'
        rec = dict(sess=sid, n=k, cln=ev[ci]['ln'], cts=ev[ci]['ts'], pop=pop, digs=digs, n_adv=len(advs), n_ok=len(okadv), denied=len(advs) - len(okadv), nev=len(seg), first_ok=first_ok)
        if okadv:
            a = okadv[0]; rec['adv'] = a
            ai = next(i for i, e in enumerate(seg) if e['kind'] == 'use' and e['ln'] == a['ln'] and e['name'] in ADV)
            pre = []
            for e in seg[:ai]:
                if e['kind'] == 'think': pre.append('THINK: ' + re.sub(r'\s+', ' ', e['text'])[:600])
                elif e['kind'] == 'text' and e['role'] == 'assistant': pre.append('SAY: ' + re.sub(r'\s+', ' ', e['text'])[:450])
                elif e['kind'] == 'use':
                    r2 = res.get(e['id']); pre.append(sh(e, 90) + (' [DENIED/ERR]' if r2 and r2.get('err') else ''))
            rec['pre'] = pre
            post = []; n = 0
            for e in seg[ai + 1:]:
                if e['kind'] == 'text' and e['role'] == 'assistant': post.append('SAY: ' + re.sub(r'\s+', ' ', e['text'])[:350])
                elif e['kind'] == 'think': post.append('THINK: ' + re.sub(r'\s+', ' ', e['text'])[:300])
                elif e['kind'] == 'use':
                    r2 = res.get(e['id']); post.append(sh(e, 120) + (' [DENIED/ERR]' if r2 and r2.get('err') else '')); n += 1
                    if n >= 10: break
            rec['post'] = post
        out.append(rec)
json.dump(out, open(D + 'dossiers.json', 'w'))
import collections
print(len(out), 'compactions;', 'with ok advisor:', sum(1 for r in out if r['n_ok']))
print(collections.Counter(r['pop'] for r in out))
print('advisor secs, first ok per compaction:', sum(r['adv']['secs'] or 0 for r in out if 'adv' in r))
