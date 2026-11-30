import json, collections, pickle
S = '../'
bk = {}
for l in open(S + 'out.efQCR6/units.jsonl'):
    u = json.loads(l)
    if u['kind'] == 'lead': bk[u['sess']] = 'pipeline' if any(k.split('|', 1)[0] != 'pre-step' for k in u['tok']) else ('ai-dlc-update' if u['skills'].get('ai-dlc-update') else 'other')
c = collections.Counter()
for l in open(S + 'out.efQCR6/segs.jsonl'):
    s = json.loads(l)
    if s['kind'] == 'lead' and s['sprint'] == 324: c[bk.get(s['sess'])] += s['op_wait']; c['ALL'] += s['op_wait']
print('segs.jsonl s324 lead op_wait h by bucket:', {k: round(v / 3600, 2) for k, v in c.items()})
rows, usage = pickle.load(open(open('dump_on.path').read().strip() + '/rows.pkl', 'rb'))
# pipeline s324 rows before the branch's first commit and the two named segments
B = '2026-11-21T01:57:10'
a = collections.Counter()
for r in rows:
    if r['sp'] == 324 and r['bk'] == 'pipeline' and r['c'] != 'x' and r['t'] < B: a[(r['s'][:8], r['step'])] += r['gap']
print('pipeline s324 before 11-21T01:57:10Z by (sess,label) h:', {k: round(v / 3600, 2) for k, v in a.items() if v > 60})
d = sum(r['gap'] for r in rows if r['sp'] == 324 and r['bk'] == 'pipeline' and r['c'] != 'x' and '2026-11-21T00:09' <= r['t'] <= '2026-11-21T01:17:59' and r['step'] == 'deploy-validate')
print('deploy-validate 11-21 00:09-01:17 h', round(d / 3600, 2))
u = collections.defaultdict(lambda: [None, 0.0])
for r in rows:
    if r['sp'] == 324 and r['bk'] == 'ai-dlc-update' and r['c'] != 'x':
        x = u[r['s'][:8]]; x[0] = min(x[0] or r['t'], r['t']); x[1] += r['gap']
pre = {k: (v[0][:16], round(v[1] / 3600, 2)) for k, v in u.items() if v[0] < B}
print('update sessions starting before branch:', len(pre), pre, 'sum h', round(sum(v[1] for v in u.values() if v[0] < B) / 3600, 2))
# d624a92f 11-26 03:15 label
e = collections.Counter()
for r in rows:
    if r['s'].startswith('d624a92f') and '2026-11-26T03:10' <= r['t'] <= '2026-11-26T04:30': e[r['step']] += 1
print('d624a92f labels 03:10-04:30:', dict(e))
