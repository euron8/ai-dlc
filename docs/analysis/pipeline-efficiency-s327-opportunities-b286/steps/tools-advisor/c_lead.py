import json, collections, os, datetime as dt
D = os.path.dirname(os.path.abspath(__file__))
C = [json.loads(l) for l in open(D + '/consults.jsonl')]
L = sorted([c for c in C if c['lead']], key=lambda c: c['s'])
calls = [json.loads(l) for l in open(D + '/calls.jsonl') if '"lead": true' in l]
comps = collections.defaultdict(list)
for p in {c['path'] for c in L}:
    for raw in open(p):
        if 'compact_boundary' in raw:
            r = json.loads(raw)
            if r.get('subtype') == 'compact_boundary':
                comps[p].append(dt.datetime.fromisoformat(r['timestamp'].replace('Z', '+00:00')).timestamp())
ok = [c for c in L if c['e'] and not c['err']]
prev = {}
post = 0
rows = []
lo, hi = 1796932006, 1798003000
for c in ok:
    last = prev.get(c['path'], 0)
    pc = any(last < t < c['s'] for t in comps[c['path']])
    prev[c['path']] = c['s']
    post += pc
    rows.append((pc, c))
ncomp = sum(1 for p in comps for t in comps[p] if 1797104806 < t < 1797998400)
print('lead consults', len(L), 'ok', len(ok), 'err', sum(1 for c in L if c['err']), 'first-after-compaction', post, 'compactions in lead transcripts with consults', sum(len(v) for v in comps.values()))
print('tool', collections.Counter(c['name'] for c in L), 'sessions', len({c['unit'] for c in L}))
ge = collections.Counter()
for c in ok:
    ge['with_text' if c['advice'] else 'redacted'] += 1
print(ge, 'post-compaction seconds', round(sum(c['e'] - c['s'] for p, c in rows if p)), 'other', round(sum(c['e'] - c['s'] for p, c in rows if not p)))
with open(D + '/lead.txt', 'w') as f:
    for i, (pc, c) in enumerate(rows):
        a = c['advice'].replace('\n', ' ')
        nxt = ' // '.join(v[:110] for k, v in c['after'][:3] if k in ('text', 'send', 'bash', 'mut')).replace('\n', ' ')
        f.write('%d %s %s %ds %s | ADV: %s | THEN: %s\n' % (i, 'R' if pc else '-', dt.datetime.utcfromtimestamp(c['s']).strftime('%d %H:%M'), c['e'] - c['s'], c['unit'][:6], a[:330], nxt[:300]))
