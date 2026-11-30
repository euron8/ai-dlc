import sys, collections
sys.path.insert(0, '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tokens.kPVjzJ')
from lib import *
from t1lib import D5
SZ = {'qa': 38206, 'code-reviewer': 34188, 'adversary': 34321, 'remediator': 26776, 'dev': 30665}
R = load(324); tot = 0; by = collections.Counter()
for r in R:
    if r['role'] in SZ and r['calls']:
        cut = (SZ[r['role']] - 16384) / 2.5
        a, b, c, d = r['p']; k = len(r['calls'])
        v = cut * (D5.get(r['model'], 0) + (k - 1) * c) / 1e6
        by[r['role']] += v; tot += v
print({k: round(v, 1) for k, v in by.items()}, 'total', round(tot, 1))
