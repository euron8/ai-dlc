import sys, json, collections, statistics
sys.path.insert(0, '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tokens.kPVjzJ')
from lib import *
D5 = {'opus': 5, 'sonnet': 2.5, 'haiku': .125}
def dol(r, rate):  # rate 1h|5m|tier
    a, b, c, d = r['p']
    m = r['model']
    w1 = sum(x[6] for x in r['calls'])
    if rate == '1h': cw = r['cw'] * d
    elif rate == '5m': cw = r['cw'] * D5.get(m, 0)
    else: cw = w1 * d + (r['cw'] - w1) * D5.get(m, 0)
    return (r['i'] * a + r['o'] * b + r['cr'] * c + cw) / 1e6
S = {}
for s in (323, 324):
    R = load(s); S[s] = R
    print(f'--- s{s} spawns {len(R)} calls {sum(len(r["calls"]) for r in R)}  '
          f'$1h {sum(dol(r,"1h") for r in R):.1f} $5m {sum(dol(r,"5m") for r in R):.1f} $tier {sum(dol(r,"tier") for r in R):.1f}  '
          f'check lib-c {sum(r["c"] for r in R):.1f}  1h-written-tokens {sum(x[6] for r in R for x in r["calls"])/1e6:.1f}M')
    print('  tokens M: in %.1f cw %.1f cr %.1f out %.1f; cr share of (in+cw+cr) %.1f%%' % (
        sum(r['i'] for r in R)/1e6, sum(r['cw'] for r in R)/1e6, sum(r['cr'] for r in R)/1e6, sum(r['o'] for r in R)/1e6,
        100*sum(r['cr'] for r in R)/(sum(r['i']+r['cw']+r['cr'] for r in R))))
    # split $ 1h
    a1 = collections.Counter()
    for r in R:
        a, b, c, d = r['p']
        a1['in'] += r['i']*a/1e6; a1['cw'] += r['cw']*d/1e6; a1['cr'] += r['cr']*c/1e6; a1['out'] += r['o']*b/1e6
    print('  $ split 1h:', {k: round(v, 1) for k, v in a1.items()})
    bym = collections.defaultdict(lambda: [0, 0, 0.0, 0.0])
    for r in R:
        x = bym[r['model']]; x[0] += 1; x[1] += len(r['calls']); x[2] += dol(r, '1h'); x[3] += dol(r, '5m')
    print('  by model (spawns, calls, $1h, $5m):', {k: [v[0], v[1], round(v[2], 1), round(v[3], 1)] for k, v in bym.items()})
print()
def table(key, name, top=40):
    print('=== by', name)
    rows = []
    allk = set()
    for s in S:
        for r in S[s]: allk.add(key(r))
    for k in allk:
        row = [k]
        for s in S:
            v = [r for r in S[s] if key(r) == k]
            n = len(v)
            row += [n, sum(len(r['calls']) for r in v), sum(dol(r, '1h') for r in v), sum(dol(r, '5m') for r in v),
                    sum(r['cr'] for r in v)/1e6, sum(r['cw'] for r in v)/1e6, sum(r['i'] for r in v)/1e6, sum(r['o'] for r in v)/1e6]
        rows.append(row)
    rows.sort(key=lambda x: -(x[4] + x[12]))
    print(f'{name:44s} | s323: n calls $1h $5m crM cwM inM outM | s324: same')
    for row in rows[:top]:
        print(f'{str(row[0])[:44]:44s} | ' + ' '.join(f'{x:.1f}' if isinstance(x, float) else str(x) for x in row[1:9]) + ' | ' + ' '.join(f'{x:.1f}' if isinstance(x, float) else str(x) for x in row[9:17]))
    return rows
table(lambda r: r['role'], 'role')
table(lambda r: r['step'].split('[')[0], 'step', 30)
table(lambda r: r['model'], 'model')
