import sys, collections
sys.path.insert(0, '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tokens.kPVjzJ')
from lib import *
from t1lib import D5
B = ['2026-11-22T17:44:05Z', '2026-11-28T02:52:18Z']
for s in (323, 324):
    R = load(s); g = collections.defaultdict(lambda: [0, 0.0, 0.0, 0])
    for r in R:
        k = 'S323' if s == 323 else ('E<=1' if r['start'] < B[0] else 'E2-E3' if r['start'] < '2026-11-27T21:52:00Z' else 'E4-E5')
        k = 'S323' if s == 323 else ('pre-0.1229' if r['start'] < B[0] else 'chunked, pre-0.1276' if r['start'] < '2026-11-28T02:52:18Z' else '0.1277+')
        a, b, c, d = r['p']; n = len(r['calls'])
        for t in r['tools']:
            if t[0] == 'Read' and 'team-roles/' in (t[1] or '') and t[4] is not None:
                tok = t[4] / BPT; ci = t[6]
                x = g[k]; x[0] += 1; x[1] += t[4]; x[2] += tok * (D5.get(r['model'], 0) + max(0, n - 1 - ci) * c) / 1e6
        g[k][3] += 1 if False else 0
    for k, v in g.items(): print(s, k, 'role-file Read calls', v[0], 'result MB', round(v[1] / 1e6, 1), '$5m (write once + later reads)', round(v[2], 1))
