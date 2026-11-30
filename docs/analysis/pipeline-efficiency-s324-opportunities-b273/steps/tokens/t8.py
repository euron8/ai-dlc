import sys, statistics, collections
sys.path.insert(0, '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tokens.kPVjzJ')
from lib import *
from t1lib import dol, D5
def fixed(r, rate):
    if not r['calls']: return 0
    a, b, c, d = r['p']; w = d if rate == '1h' else D5.get(r['model'], 0)
    c0 = r['calls'][0]; F = c0[1] + c0[2] + c0[3]
    return F * (w + (len(r['calls']) - 1) * c) / 1e6
res = {}
for s in (323, 324):
    R = load(s)
    tot5 = sum(dol(r, '5m') for r in R); tot1 = sum(dol(r, '1h') for r in R)
    f5 = sum(fixed(r, '5m') for r in R); f1 = sum(fixed(r, '1h') for r in R)
    print(f's{s}: fixed first-request $5m {f5:.1f} of {tot5:.1f} = {100*f5/tot5:.0f}% ; $1h {f1:.1f} of {tot1:.1f} = {100*f1/tot1:.0f}%; mean F0 {statistics.mean(r["calls"][0][1]+r["calls"][0][2]+r["calls"][0][3] for r in R if r["calls"])/1e3:.1f}K tokens, F0 sum {sum(r["calls"][0][1]+r["calls"][0][2]+r["calls"][0][3] for r in R if r["calls"])/1e6:.1f}M')
    by = collections.defaultdict(lambda: [0, 0.0, 0.0, 0.0])
    for r in R:
        x = by[r['role']]; x[0] += 1; x[1] += fixed(r, '5m'); x[2] += dol(r, '5m'); x[3] += fixed(r, '1h')
    for k, v in sorted(by.items(), key=lambda kv: -kv[1][1])[:9]:
        print(f'   {k:24s} n {v[0]:4d} fixed$5m {v[1]:6.1f} of {v[2]:6.1f} ({100*v[1]/v[2]:.0f}%)  fixed$1h {v[3]:6.1f}')
    # project block still present (tail0 first >20000)
    pb = [r for r in R if r['calls'] and r['comp'].get('tail') and r['comp']['tail'][0][1][0] > 20000]
    blk = collections.Counter(); bd = 0.0; bd1 = 0.0
    for r in pb:
        a, b, c, d = r['p']; B = r['comp']['tail'][0][1][0] / 2.5
        bd += B * (D5.get(r['model'], 0) + (len(r['calls']) - 1) * c) / 1e6; bd1 += B * (d + (len(r['calls']) - 1) * c) / 1e6; blk[r['role']] += 1
    print(f'   spawns carrying the project block: {len(pb)} of {len(R)}; block $5m {bd:.1f} $1h {bd1:.1f}; roles {blk.most_common(6)}; median block bytes {statistics.median(r["comp"]["tail"][0][1][0] for r in pb):.0f}')
