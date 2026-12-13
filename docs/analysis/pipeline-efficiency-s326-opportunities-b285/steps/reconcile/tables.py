"""tables.py: per-step tables from the two dumps. Prints to stdout."""
import sys, json, pickle, collections, os
R = os.path.dirname(os.path.abspath(__file__)) + '/'
S = os.path.dirname(os.path.dirname(R.rstrip('/'))) + '/' if False else R + '../'
ON, OFF = open(R + 'dump_on.path').read().strip(), open(R + 'dump_off.path').read().strip()
OO, OF = S + 'out.efQCR6', S + 'outoff.yzxEqK'
P = {'opus': (4, 20, 0.2, 8), 'sonnet': (2, 10, 0.2, 4), 'haiku': (.1, .5, .01, .2), 'fable': (10, 50, .25, 20)}
P5 = {f: (i, o, cr, 1.25 * i) for f, (i, o, cr, cw) in P.items()}
def fam(m):
    m = (m or '?').lower()
    for k in ('opus', 'sonnet', 'haiku', 'fable'):
        if k in m: return k
    return 'local'
def usd(tok, Pp):
    t = 0.0
    for k, d in tok.items():
        f = fam(k.split('|', 1)[1])
        if f == 'local': continue
        i, o, cr, cw = Pp[f]
        t += (d[0] * i + d[3] * o + d[2] * cr + d[1] * cw) / 1e6
    return t
ORD = ['carry-over-evaluation', 'requirements', 'architecture', 'ui-direction', 'stories-test-strategy']
LATE = ['sprint-review', 'deploy-validate', 'retro']
ROWS = ORD[:4] + ['stories-test-strategy', 'implementation build', 'implementation gates'] + LATE + ['route/handoff/pre-step', 'other steps']
ROWS = ['carry-over-evaluation', 'requirements', 'architecture', 'ui-direction', 'stories-test-strategy', 'implementation build', 'implementation gates', 'sprint-review', 'deploy-validate', 'retro', 'route/handoff/pre-step', 'other steps']
def rowof(st):
    g = st.startswith('gate-validation')
    b = st[16:-1] if g else st
    if b == 'implementation': return 'implementation gates' if g else 'implementation build'
    if b in ('route', 'handoff', 'pre-step', 'route-fresh-start'): return 'route/handoff/pre-step'
    if b in ORD or b in LATE: return b
    return 'other steps'
def load(D, O):
    rows, usage = pickle.load(open(D + '/rows.pkl', 'rb'))
    units = {}
    bucket = {}
    for l in open(O + '/units.jsonl'):
        u = json.loads(l); units[u['unit']] = u
        if u['kind'] == 'lead':
            bucket[u['sess']] = 'pipeline' if any(k.split('|', 1)[0] != 'pre-step' for k in u['tok']) else ('ai-dlc-update' if u['skills'].get('ai-dlc-update') else 'other')
    sp = [json.loads(l) for l in open(O + '/spawns.jsonl')]
    return rows, usage, units, bucket, sp
def build(D, O, new, sprint):
    rows, usage, units, bucket, spw = load(D, O)
    T = collections.defaultdict(collections.Counter)
    for r in rows:
        if r['sp'] != sprint or r['bk'] != 'pipeline' or r['c'] == 'x': continue
        t = T[rowof(r['step'])]
        t['el'] += r['gap']
        if new:
            t[r['c'] if r['c'] != 'a' else 'a:' + r['sub']] += r['gap']
        else:
            t[r['c']] += r['gap']
        if r['cs']: t['comp'] += 1
    seen = set()
    for u in usage:
        if u['sp'] != sprint or bucket.get(u['s']) != 'pipeline': continue
        k = (u['u'], u['mid'])
        if k in seen: continue
        seen.add(k); T[rowof(u['ky'][0])]['calls'] += 1
    # spawns: pipeline-bucket lead sessions only (session prefix join)
    pb = {s[:8] for s, b in bucket.items() if b == 'pipeline'}
    nsp = 0; unj = 0; nonpipe = 0
    for s_ in spw:
        if s_['sprint'] != sprint: continue
        if s_['sess'] not in pb: nonpipe += 1; continue
        u = units.get(s_['unit'])
        if not u: continue
        t = T[rowof(s_['step'])]
        t['n'] += 1; t['d1'] += usd(u['tok'], P); t['d5'] += usd(u['tok'], P5)
        if s_['step'] == 'unjoined': unj += 1
    T['_meta']['nonpipe_spawns'] = nonpipe; T['_meta']['unjoined'] = unj
    return T
def h(x): return x / 3600
def newtable(sprint, T):
    print(f'\n### s{sprint} corrected (defaults)')
    print('| Step (with its gate) | Elapsed h | Lead own (model + tool) h | Idle, no agent running h | Lead waiting on agents under 5 min h | Operator wait h | Long agent wait h | Spawns | Subagent $ (1 h / 5 min cache write) | Lead calls | Compactions |')
    print('|---|--:|--:|--:|--:|--:|--:|--:|--:|--:|--:|')
    tot = collections.Counter()
    for k in ROWS:
        n = T[k]
        if not (n['el'] or n['n'] or n['calls']): continue
        print(f"| {k} | {h(n['el']):.1f} | {h(n['a:model']+n['a:tool']):.1f} | {h(n['a:idle']):.1f} | {h(n['a:waitag']):.1f} | {h(n['o']):.1f} | {h(n['g']):.1f} | {n['n']} | {n['d1']:.1f} / {n['d5']:.1f} | {n['calls']} | {n['comp']} |")
        for c in ('el', 'a:model', 'a:tool', 'a:idle', 'a:waitag', 'o', 'g', 'n', 'd1', 'd5', 'calls', 'comp'): tot[c] += n[c]
        chk = n['a:model'] + n['a:tool'] + n['a:idle'] + n['a:waitag'] + n['o'] + n['g'] - n['el']
        assert abs(chk) < 1e-6, (k, chk)
    n = tot
    print(f"| TOTAL | {h(n['el']):.1f} | {h(n['a:model']+n['a:tool']):.1f} | {h(n['a:idle']):.1f} | {h(n['a:waitag']):.1f} | {h(n['o']):.1f} | {h(n['g']):.1f} | {n['n']} | {n['d1']:.1f} / {n['d5']:.1f} | {n['calls']} | {n['comp']} |")
    print(f"lead model-generating {h(n['a:model']):.2f} h | tool-execution {h(n['a:tool']):.2f} h | sum of classes - elapsed (all rows) 0 asserted | spawns of non-pipeline sessions excluded: {T['_meta']['nonpipe_spawns']} | spawns with step 'unjoined' in the table: {T['_meta']['unjoined']}")
    return tot
def oldnew(sprint, To, Tn):
    print(f'\n### s{sprint} old (all switches off) -> corrected, h')
    print('| Step | Elapsed old -> new | Active old -> lead own+idle+wait new | Operator wait old -> new | Long agent wait old -> new | Spawns old -> new | Sub $ 1h old -> new | Lead calls old -> new | Compactions old -> new |')
    print('|---|--:|--:|--:|--:|--:|--:|--:|--:|')
    a = collections.Counter(); b = collections.Counter()
    for k in ROWS:
        o, n = To[k], Tn[k]
        if not (o['el'] or n['el'] or o['n'] or n['n'] or o['calls'] or n['calls']): continue
        nact = n['a:model'] + n['a:tool'] + n['a:idle'] + n['a:waitag']
        print(f"| {k} | {h(o['el']):.1f} -> {h(n['el']):.1f} | {h(o['a']):.1f} -> {h(nact):.1f} | {h(o['o']):.1f} -> {h(n['o']):.1f} | {h(o['g']):.1f} -> {h(n['g']):.1f} | {o['n']} -> {n['n']} | {o['d1']:.1f} -> {n['d1']:.1f} | {o['calls']} -> {n['calls']} | {o['comp']} -> {n['comp']} |")
        for c in ('el', 'a', 'o', 'g', 'n', 'd1', 'calls', 'comp'): a[c] += o[c]
        for c in ('el', 'o', 'g', 'n', 'd1', 'calls', 'comp'): b[c] += n[c]
        b['a'] += nact
    print(f"| TOTAL | {h(a['el']):.1f} -> {h(b['el']):.1f} | {h(a['a']):.1f} -> {h(b['a']):.1f} | {h(a['o']):.1f} -> {h(b['o']):.1f} | {h(a['g']):.1f} -> {h(b['g']):.1f} | {a['n']} -> {b['n']} | {a['d1']:.1f} -> {b['d1']:.1f} | {a['calls']} -> {b['calls']} | {a['comp']} -> {b['comp']} |")
    print('old spawns nonpipeline/unjoined:', dict(To['_meta']), 'new:', dict(Tn['_meta']))
if __name__ == '__main__':
    for sp in (324, 323):
        Tn = build(ON, OO, True, sp); To = build(OFF, OF, False, sp)
        newtable(sp, Tn)
        oldnew(sp, To, Tn)
