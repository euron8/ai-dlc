#!/usr/bin/env python3
"""s327 pull: every tool call (paired with its result) and every advisor consult, lead and subagents."""
import json, glob, os, re, datetime as dt, collections

ROOT = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
OUT = os.path.dirname(os.path.abspath(__file__))
def ts(s):
    return dt.datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
LO, HI = ts('2026-12-12T19:46:46.494Z'), ts('2026-12-23T06:00:00Z')
CLS = re.compile(r'^consult-outcome: (caught|adjusted|confirmed|ignored)\b[^\n]*', re.M)
MUT = ('Write', 'Edit', 'MultiEdit', 'NotebookEdit')

calls = open(OUT + '/calls.jsonl', 'w')
cons = open(OUT + '/consults.jsonl', 'w')
files = sorted(glob.glob(ROOT + '/*.jsonl')) + sorted(glob.glob(ROOT + '/*/subagents/*.jsonl'))
seen_c = set()
for p in files:
    if os.path.getmtime(p) < LO:
        continue
    lead = '/subagents/' not in p
    seat = 'lead'
    desc = ''
    if not lead:
        try:
            m = json.load(open(p[:-6] + '.meta.json'))
            seat = m.get('agentType') or 'unknown'
            desc = m.get('description') or ''
        except Exception:
            seat = 'unknown'
    unit = os.path.basename(p)[:-6]
    pend = {}
    events = []          # ordered (t, kind, payload) for consults
    usage = {}           # message id -> advisor iterations
    mid_of = {}
    first_t = last_t = None
    compacted = None
    for raw in open(p, errors='replace'):
        try:
            r = json.loads(raw)
        except Exception:
            continue
        t = r.get('timestamp')
        if not t:
            continue
        tt = ts(t)
        if tt < LO or tt > HI:
            continue
        first_t = first_t or tt
        last_t = tt
        if r.get('subtype') == 'compact_boundary':
            compacted = tt
            events.append((tt, 'compact', None))
        m = r.get('message') or {}
        c = m.get('content')
        mid = m.get('id')
        its = (m.get('usage') or {}).get('iterations') or []
        adv = [i for i in its if i.get('type') == 'advisor_message']
        if adv and mid:
            usage[mid] = adv
        if not isinstance(c, list):
            continue
        for b in c:
            if not isinstance(b, dict):
                continue
            bt = b.get('type')
            if bt in ('tool_use', 'server_tool_use'):
                bid = b.get('id')
                if bid in pend:
                    continue
                pend[bid] = (tt, b.get('name'), b.get('input') or {})
                if b.get('name') in ('advisor', 'mcp__advisor__consult'):
                    if bid in seen_c:
                        continue
                    seen_c.add(bid)
                    events.append((tt, 'consult', {'id': bid, 'mid': mid, 'name': b.get('name')}))
                elif b.get('name') in MUT:
                    events.append((tt, 'mut', (b.get('input') or {}).get('file_path', '')))
                elif b.get('name') == 'Bash':
                    events.append((tt, 'bash', (b.get('input') or {}).get('command', '')[:300]))
                elif b.get('name') == 'SendMessage':
                    events.append((tt, 'send', str((b.get('input') or {}).get('message', ''))[:600]))
            elif bt in ('tool_result', 'advisor_tool_result'):
                u = b.get('tool_use_id')
                if u not in pend or pend[u] is None:
                    continue
                st, name, inp = pend[u]
                pend[u] = None
                cc = b.get('content')
                if bt == 'advisor_tool_result':
                    err = isinstance(cc, dict) and (cc.get('type') == 'advisor_tool_result_error' or 'error_code' in cc)
                    ecode = cc.get('error_code') if err else None
                    rtype = cc.get('type') if isinstance(cc, dict) else None
                    text = cc.get('text', '') if isinstance(cc, dict) else ''
                else:
                    err = bool(b.get('is_error'))
                    text = cc if isinstance(cc, str) else ' '.join(x.get('text', '') for x in cc or [] if isinstance(x, dict))
                    ecode = text[:150] if err else None
                    rtype = None
                if name in ('advisor', 'mcp__advisor__consult'):
                    events.append((tt, 'result', {'id': u, 'err': err, 'ecode': ecode, 'rtype': rtype, 'text': text[:20000]}))
                calls.write(json.dumps({'unit': unit, 'seat': seat, 'lead': lead, 'name': name, 's': st, 'e': tt,
                                        'err': err, 'cmd': (inp.get('command') or '')[:4000] if name == 'Bash' else '',
                                        'bg': bool(inp.get('run_in_background')),
                                        'fp': inp.get('file_path', ''), 'rlen': len(text), 'rhead': text[:300]}) + '\n')
            elif bt == 'text' and r.get('type') == 'assistant':
                events.append((tt, 'text', b.get('text') or ''))
    # join consults
    idx = [i for i, e in enumerate(events) if e[1] == 'consult']
    for k, i in enumerate(idx):
        t0, _, d = events[i]
        res = None
        line = None
        lt = None
        nxt = idx[k + 1] if k + 1 < len(idx) else len(events)
        for j in range(i + 1, len(events)):
            tj, kind, pl = events[j]
            if kind == 'result' and pl['id'] == d['id']:
                res = (tj, pl)
            elif kind == 'text' and res and not res[1]['err'] and j < nxt and line is None:
                h = CLS.search(pl)
                if h:
                    line, lt = h.group(0), j
        after = []
        ri = None
        for j in range(i + 1, len(events)):
            if events[j][1] == 'result' and events[j][2]['id'] == d['id']:
                ri = j
                break
        if ri is not None:
            for j in range(ri + 1, nxt):
                tj, kind, pl = events[j]
                if kind in ('mut', 'bash', 'send', 'text'):
                    after.append((kind, str(pl)[:400]))
        muts_after = sum(1 for j in range((ri or i) + 1, len(events)) if events[j][1] == 'mut')
        muts_before = sum(1 for j in range(0, i) if events[j][1] == 'mut')
        usd = None
        tin = tout = 0
        mdl = None
        its = usage.get(d['mid'])
        cons.write(json.dumps({'unit': unit, 'path': p, 'seat': seat, 'lead': lead, 'desc': desc, 'id': d['id'],
                               'mid': d['mid'], 'name': d['name'], 's': t0, 'e': res[0] if res else None,
                               'err': res[1]['err'] if res else None, 'ecode': res[1]['ecode'] if res else None,
                               'rtype': res[1]['rtype'] if res else None, 'advice': res[1]['text'] if res else '',
                               'line': line, 'iters': its, 'after': after[:14], 'muts_after': muts_after,
                               'muts_before': muts_before, 'last': k == len(idx) - 1,
                               'compacted_before': any(e[1] == 'compact' for e in events[:i]),
                               'first_post_compact': (lambda pr: pr)(None)}) + '\n')
    for bid, v in pend.items():
        if v is None:
            continue
        st, name, inp = v
        calls.write(json.dumps({'unit': unit, 'seat': seat, 'lead': lead, 'name': name, 's': st, 'e': None, 'err': None,
                                'cmd': (inp.get('command') or '')[:4000] if name == 'Bash' else '',
                                'bg': bool(inp.get('run_in_background')), 'fp': inp.get('file_path', ''), 'rlen': 0, 'rhead': ''}) + '\n')
