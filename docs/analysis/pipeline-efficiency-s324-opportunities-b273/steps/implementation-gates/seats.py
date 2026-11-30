"""Per-sprint gate seats for s321-s324 from out.efQCR6 spawns.jsonl + units.jsonl (read only).
Gate map: code-reviewer(-escalated) -> g1; qa -> g2; gate-adjudicator -> g3 (implementation labels only); pre-reviewer -> pre;
dev/dev-escalated/remediator seats of a story that start after that story's first g1/g2 seat -> rework; before -> build.
Step labels counted: implementation, gate-validation[implementation]. Story id from description. $ recomputed from units tok at
the all-1h rate (2 x input) and the all-5m rate (1.25 x input); control: recomputed 1h vs spawns.usd.
Outputs: seats.tsv (one row per seat), prints tables."""
import json, re, collections, datetime as dt, sys, statistics as st
O = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
HERE = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-impl-gates.Mkf44a/'
P = {'opus': (4, 20, 0.2, 8), 'sonnet': (2, 10, 0.2, 4), 'haiku': (.1, .5, .01, .2), 'fable': (10, 50, .25, 20)}
T = lambda s: dt.datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
units = {}
for l in open(O + 'units.jsonl'):
    u = json.loads(l)
    if u['kind'] == 'sub' and u['sprint'] in (321, 322, 323, 324): units[u['unit']] = u
def usd(u, rate):
    t = 0.0
    for k, v in u['tok'].items():
        model = k.split('|')[1]
        fam = [f for f in P if f in model]
        if not fam: continue
        i, o, cr, cw = P[fam[0]]
        if rate == '5m': cw = 1.25 * i
        t += (v[0] * i + v[3] * o + v[2] * cr + v[1] * cw) / 1e6
    return t
IMPL = ('implementation', 'gate-validation[implementation]')
rows = [json.loads(l) for l in open(O + 'spawns.jsonl')]
rows = [r for r in rows if r['sprint'] in (321, 322, 323, 324) and r['step'] in IMPL]
for r in rows:
    u = units.get(r['unit'])
    r['u1'] = usd(u, '1h') if u else None
    r['u5'] = usd(u, '5m') if u else None
    m = re.search(r'(?:story\s*|S324-|s324-)?(\d+)[.-](\d+)', r['description'] or '')
    r['story'] = f'{m.group(1)}-{m.group(2)}' if m else '?'
ok = [r for r in rows if r['u1'] is not None and r['usd']]
print('control: seats', len(rows), 'with units', len(ok), 'sum spawns.usd', round(sum(r['usd'] for r in ok), 1), 'sum recomputed 1h', round(sum(r['u1'] for r in ok), 1), '5m', round(sum(r['u5'] for r in ok), 1))
GATE = {'code-reviewer': 'g1', 'code-reviewer-escalated': 'g1', 'qa': 'g2', 'gate-adjudicator': 'g3', 'pre-reviewer': 'pre'}
def storyset(sp):
    return {321: None, 322: None, 323: None, 324: {'1-1','1-2','1-3','1-4','2-1','2-2','2-3','3-1','3-2','4-1','5-1','5-2','5-3','5-4','5-5','5-6','5-7','5-8','5-9'}}[sp]
by = collections.defaultdict(list)
for r in rows:
    by[(r['sprint'], r['story'])].append(r)
out = open(HERE + 'seats.tsv', 'w')
for r in rows:
    g = GATE.get(r['role'])
    if g is None and r['role'] in ('dev', 'dev-escalated', 'remediator', 'protected-path-editor'):
        firsts = [T(x['start']) for x in by[(r['sprint'], r['story'])] if GATE.get(x['role']) in ('g1', 'g2')]
        g = ('rework' if firsts and T(r['start']) > min(firsts) else 'build') if r['role'] != 'remediator' else 'remed'
    r['g'] = g
    out.write('\t'.join(str(x) for x in (r['sprint'], r['story'], g, r['role'], r['start'], r['end'], r['minutes'], r['usd'], round(r['u1'] or 0, 3), round(r['u5'] or 0, 3), r['step'], (r['description'] or '')[:60])) + '\n')
print('\nsprint gate seats $1h $5m minutes (story-parsed / unparsed seats)')
agg = collections.defaultdict(lambda: [0, 0.0, 0.0, 0.0, 0])
for r in rows:
    if r['g']:
        a = agg[(r['sprint'], r['g'])]; a[0] += 1; a[1] += r['u1'] or r['usd'] or 0; a[2] += r['u5'] or 0; a[3] += r['minutes'] or 0; a[4] += (r['story'] == '?')
for k in sorted(agg):
    a = agg[k]; print(k, a[0], round(a[1], 1), round(a[2], 1), round(a[3]), a[4])
