import pickle, collections
R = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/reconcile.1TwBiS/'
rows, usage = pickle.load(open(open(R + 'dump_on.path').read().strip() + '/rows.pkl', 'rb'))
Q = [r for r in rows if r['sp'] == 323 and r['bk'] == 'ai-dlc-update' and r['c'] != 'x']
early = [r for r in Q if r['t'] < '2026-11-13T08:00:00']
a = collections.Counter()
for r in early: a[r['s'][:8]] += r['gap']
print('s323 update sessions', len({r['s'] for r in Q}), 'with records before 11-13T08:00Z:', {k: round(v/3600, 2) for k, v in a.items()}, 'total h', round(sum(a.values())/3600, 2))
b = collections.Counter()
for r in Q:
    if r['t'] >= '2026-11-13T08:00:00': b[r['c']] += r['gap']
print('after 11-13T08:00Z: elapsed', round(sum(b.values())/3600, 2), 'active', round(b['a']/3600, 2), 'sessions', len({r['s'] for r in Q if r['t'] >= '2026-11-13T08:00:00'}))
