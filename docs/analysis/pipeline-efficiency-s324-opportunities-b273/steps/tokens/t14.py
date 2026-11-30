import sys, collections, statistics
sys.path.insert(0, '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tokens.kPVjzJ')
from lib import *
from t1lib import D5, dol
R = load(324)
tot = 0; by = collections.defaultdict(lambda: [0, 0.0, 0.0]); n = 0
for r in R:
    if not r['calls'] or not r['comp'].get('sys'): continue
    sb = sum(r['comp']['sys']) - 2350
    if sb < 5000: continue
    a, b, c, d = r['p']; k = len(r['calls'])
    cost = sb / 2.5 * (D5.get(r['model'], 0) + (k - 1) * c) / 1e6
    x = by[r['role']]; x[0] += 1; x[1] += cost; x[2] += sb / 2.5
    tot += cost; n += 1
print('s324 spawns whose system prompt carries an embedded role contract (>5 KB over base):', n, 'of', len(R), 'cost $5m', round(tot, 1))
for k, v in sorted(by.items(), key=lambda kv: -kv[1][1])[:10]: print(f'  {k:24s} n {v[0]:4d} ${v[1]:6.1f}  mean tokens {v[2]/v[0]:6.0f}')
