import sys, statistics, collections, json
from datetime import datetime
sys.path.insert(0, '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tokens.kPVjzJ')
from lib import *
from t1lib import dol, D5
def ts(x): return datetime.fromisoformat(x.replace('Z', '+00:00')).timestamp()
for s in (323, 324):
    R = load(s)
    n = 0; tok = 0; d_exp = 0.0; d_prem = 0.0; tw = 0
    rolecount = collections.Counter()
    for r in R:
        a, b, cr_, cw_ = r['p']; w5 = D5.get(r['model'], 0)
        cs = r['calls']
        for i in range(1, len(cs)):
            gap = ts(cs[i][0]) - ts(cs[i-1][0])
            ctxp = cs[i-1][1] + cs[i-1][2] + cs[i-1][3]
            if gap > 300 and cs[i][2] > 0.8 * ctxp and ctxp > 20000:
                n += 1; tok += cs[i][2]; d_exp += cs[i][2] * (w5 - cr_) / 1e6; rolecount[r['role']] += 1
        d_prem += r['cw'] * (cw_ - w5) / 1e6
    print(f's{s}: calls that rewrote ~whole context after a >300 s gap: {n}, {tok/1e6:.1f}M cw tokens, excess over a cache read ${d_exp:.1f} (5m rate); premium if ALL writes were 1h-tier: +${d_prem:.1f}; net of 1h tier = ${d_prem - d_exp:+.1f}  roles {rolecount.most_common(4)}')
    # dups in time: same role+desc started within 10 min and overlapping
    meta = {}
    for l in open('/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/spawns.jsonl'):
        m = json.loads(l)
        if m['sprint'] == s: meta[m['unit']] = m
    by = collections.defaultdict(list)
    for r in R:
        m = meta[r['unit']]; by[(r['role'], m['description'].strip().lower())].append((m['start'], m['end'], r['unit'], dol(r, '5m')))
    close = 0; cd = 0.0; ex = []
    for k, v in by.items():
        v.sort()
        for i in range(1, len(v)):
            if ts(v[i][0]) - ts(v[i-1][0]) < 600:
                close += 1; cd += v[i][3]; ex.append(k)
    print(f'   same role+description started <10 min after another: {close} spawns ${cd:.1f}; examples {ex[:4]}')
    # trivial spawns: <=3 calls
    tr = [r for r in R if 0 < len(r['calls']) <= 3]
    print(f'   spawns with <=3 calls: {len(tr)} ${sum(dol(r,"5m") for r in tr):.1f}; by role {collections.Counter(r["role"] for r in tr).most_common(4)}')
