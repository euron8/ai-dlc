import sys, collections
sys.path.insert(0, '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tokens.kPVjzJ')
from lib import *
from t1lib import D5
R = load(324)
G = collections.defaultdict(lambda: collections.defaultdict(lambda: [0, 0, 0.0]))
for r in R:
    g = 'E2-E3 (0.1229..0.1275)' if '2026-11-22T17:44:05Z' <= r['start'] < '2026-11-28T02:52:18Z' else ('0.1277+' if r['start'] >= '2026-11-28T02:52:18Z' else None)
    if not g: continue
    a, b, c, d = r['p']; n = len(r['calls'])
    x = G[g][r['role']]; x[0] += 1
    for t in r['tools']:
        if t[0] == 'Read' and 'team-roles/' in (t[1] or '') and t[4] is not None and not t[5]:
            x[1] += 1; x[2] += t[4] / BPT * (D5.get(r['model'], 0) + max(0, n - 1 - t[6]) * c) / 1e6
for g, d in G.items():
    print(g)
    for role, v in sorted(d.items(), key=lambda kv: -kv[1][2])[:8]:
        print(f'   {role:22s} spawns {v[0]:4d} role-file reads {v[1]:4d} ({v[1]/v[0]:.2f}/spawn) ${v[2]:.1f} ({v[2]/v[0]:.3f}/spawn)')
