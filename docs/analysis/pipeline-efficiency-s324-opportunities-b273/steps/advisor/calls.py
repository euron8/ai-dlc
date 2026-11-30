#!/usr/bin/env python3 -I
"""All advisor calls of the s324 lead sessions, window-filtered. Out: calls.json (one row per advisor tool_use),
comp.json (one row per compact_boundary in window). Read-only on transcripts."""
import json, glob, re
from datetime import datetime
R = '/Users/n8/.claude/projects/-Users-n8-git-graph/'
B = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/'
OUT = B + 'advisor324/'
W0 = '2026-11-20T04:17:36'; W1 = '2026-11-29T21:59:58'
T = lambda s: datetime.fromisoformat(s.replace('Z', '+00:00'))
ADV = ('advisor', 'mcp__advisor__consult')
GATE = ('Agent', 'Task', 'Write', 'Edit')
ids = sorted({i for i in json.load(open(B + 's324_leads.json'))})
calls = []; comps = []; sessinfo = []
for sid in ids:
    fs = glob.glob(R + sid + '*.jsonl')
    if not fs: sessinfo.append((sid, 'NOFILE')); continue
    rows = []
    for i, l in enumerate(open(fs[0]), 1):
        try: r = json.loads(l)
        except Exception: continue
        r['_ln'] = i; rows.append(r)
    ev = []
    for r in rows:
        ts = r.get('timestamp')
        if r.get('subtype') == 'compact_boundary':
            ev.append(dict(ln=r['_ln'], ts=ts, kind='COMPACT')); continue
        if r.get('type') not in ('user', 'assistant'): continue
        m = r.get('message', {}); c = m.get('content') if isinstance(m, dict) else None
        if isinstance(c, str):
            ev.append(dict(ln=r['_ln'], ts=ts, role=r['type'], kind='str', text=c)); continue
        if not isinstance(c, list): continue
        for b in c:
            t = b.get('type')
            if t == 'text': ev.append(dict(ln=r['_ln'], ts=ts, role=r['type'], kind='text', text=b['text']))
            elif t == 'thinking' and b.get('thinking'): ev.append(dict(ln=r['_ln'], ts=ts, role='assistant', kind='think', text=b['thinking']))
            elif t in ('tool_use', 'server_tool_use'): ev.append(dict(ln=r['_ln'], ts=ts, role='assistant', kind='use', name=b['name'], id=b['id'], inp=b.get('input')))
            elif t in ('tool_result', 'advisor_tool_result'):
                cc = b.get('content')
                if isinstance(cc, list): cc = '\n'.join(x.get('text', '') if isinstance(x, dict) else str(x) for x in cc)
                ev.append(dict(ln=r['_ln'], ts=ts, role='user', kind='res', id=b.get('tool_use_id'), text=str(cc), err=b.get('is_error')))
    res = {e['id']: e for e in ev if e['kind'] == 'res'}
    cidx = [i for i, e in enumerate(ev) if e['kind'] == 'COMPACT']
    segstart = 0; ncomp = 0; last_comp = None
    # per event: index of last compaction before it
    lastc = [None] * len(ev); cur = None
    for i, e in enumerate(ev):
        if e['kind'] == 'COMPACT': cur = i
        lastc[i] = cur
    n_in = 0
    for ci in cidx:
        if W0 <= ev[ci]['ts'][:19] <= W1:
            comps.append(dict(sess=sid, cln=ev[ci]['ln'], cts=ev[ci]['ts'], ci=ci))
    for i, e in enumerate(ev):
        if e['kind'] != 'use' or e['name'] not in ADV: continue
        if not (W0 <= e['ts'][:19] <= W1): continue
        n_in += 1
        rs = res.get(e['id'])
        c = lastc[i]
        # tool uses after, next 3
        nxt = []
        for x in ev[i + 1:i + 60]:
            if x['kind'] == 'use' and x['name'] not in ADV:
                nxt.append((x['name'], json.dumps(x['inp'])[:220]));
                if len(nxt) >= 3: break
        # position relative to compaction
        digread = False; first_gate_before = False; advs_before = 0; nuse_before = 0; denied_gate_before = 0
        if c is not None:
            for x in ev[c + 1:i]:
                if x['kind'] == 'use':
                    nuse_before += 1
                    if x['name'] == 'Read' and 'postcompact-digest' in json.dumps(x['inp']): digread = True
                    if x['name'] in ADV: advs_before += 1
                    if x['name'] in GATE:
                        r2 = res.get(x['id'])
                        if r2 and r2.get('err'): denied_gate_before += 1
                        else: first_gate_before = True
        pre_text = [x['text'][:500] for x in ev[max(0, i - 12):i] if x['kind'] in ('text','think') and x['role'] == 'assistant'][-3:]
        post = []
        for x in ev[i + 1:i + 80]:
            if x['kind'] == 'COMPACT': post.append('--COMPACT--'); break
            if x['kind'] == 'text' and x['role'] == 'assistant': post.append('SAY: ' + re.sub(r'\s+', ' ', x['text'])[:400])
            elif x['kind'] == 'think': post.append('THINK: ' + re.sub(r'\s+', ' ', x['text'])[:400])
            elif x['kind'] == 'use' and x['name'] not in ADV:
                r2 = res.get(x['id']); post.append((x['name'] + ': ' + re.sub(r'\s+', ' ', json.dumps(x['inp']))[:150]) + (' [DENIED/ERR]' if r2 and r2.get('err') else ''))
            if len(post) >= 14: break
        calls.append(dict(sess=sid, ln=e['ln'], ts=e['ts'], id=e['id'], res_ln=rs['ln'] if rs else None, res_ts=rs['ts'] if rs else None,
                          err=bool(rs and rs.get('err')), noresult=rs is None, secs=(T(rs['ts']) - T(e['ts'])).total_seconds() if rs else None,
                          rlen=len(rs['text']) if rs else 0, text=rs['text'] if rs else None,
                          comp_ln=ev[c]['ln'] if c is not None else None, comp_ts=ev[c]['ts'] if c is not None else None,
                          digread=digread, advs_before=advs_before, nuse_before=nuse_before, gate_ok_before=first_gate_before,
                          denied_gate_before=denied_gate_before, nxt=nxt, pre_text=pre_text, post=post, i=i))
    sessinfo.append((sid, fs[0].split('/')[-1], len(rows), n_in))
json.dump(calls, open(OUT + 'calls.json', 'w'))
json.dump(comps, open(OUT + 'comp.json', 'w'))
print(len(calls), 'advisor calls;', len(comps), 'compactions in window;', len(ids), 'sessions')
for s in sessinfo: print(s)
