"""tab.py: totals table s324-s327 + per-step s325/s327 (+update sessions, overnight split of s327 asks). Uses tables_lib."""
import sys, os, re, json, pickle, collections, datetime as dt
R = os.path.dirname(os.path.abspath(__file__)) + '/'
sys.path.insert(0, R)
import tables_lib as t
NEW = {'opus': (4, 20, 0.2, 8), 'sonnet': (2, 10, 0.1, 4), 'haiku': (.1, .5, .01, .2), 'fable': (10, 50, .25, 20), 'fable52': (8, 40, .2, 16)}
of = t.fam
t.fam = lambda m: 'fable52' if m and 'fable-5-2' in m else of(m)
t.P = NEW
t.P5 = {f: (i, o, cr, 1.25 * i) for f, (i, o, cr, cw) in NEW.items()}
def T(s): return dt.datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
D = R + (sys.argv[1] if len(sys.argv) > 1 else 'v_defaults')
rows, usage, units, bucket, spw = t.load(D, D)
def info(sp):
    out = {}
    for l in open(D + '/roll.txt'):
        if l.startswith('s%d TOTAL' % sp):
            m = re.search(r'API \$(\d+) \(lead (\d+) sub (\d+)\) \| token-eq \$(\d+)', l); out.update(api=m[1], lead=m[2], sub=m[3], te=m[4])
            m = re.search(r'per story \((\d+)\)', l); out['st'] = int(m[1]) if m else None
        if l.startswith('s%d ADVISOR' % sp):
            m = re.search(r'pipeline \$([\d.]+) \(lead ([\d.]+) sub ([\d.]+); (\d+) it', l); out.update(adv=m[1], advl=m[2], advs=m[3], advn=m[4])
    return out
KEYS = ['el', 'a:model', 'a:tool', 'a:idle', 'a:waitag', 'o', 'g', 'n', 'd1', 'd5', 'calls', 'comp']
h = lambda x: x / 3600
SPS = [324, 325, 326, 327]
TT = {}
for sp in SPS:
    X = t.build(D, D, True, sp); c = collections.Counter()
    for k in t.ROWS:
        for key in KEYS: c[key] += X[k][key]
    TT[sp] = (X, c)
def row(l, f): print('| ' + l + ' | ' + ' | '.join(f(s) for s in SPS) + ' |')
print('| | ' + ' | '.join('s%d' % s for s in SPS) + ' |'); print('|---|' + '--:|' * 4)
I = {s: info(s) for s in SPS}
row('Stories', lambda s: str(I[s]['st'] or '- (14, unfinished)'))
for l, k in (('In-session hours', 'el'), ('lead model generating', 'a:model'), ('lead tool execution', 'a:tool'), ('lead idle, no agent running', 'a:idle'), ('waiting on agents <5 min', 'a:waitag'), ('operator wait', 'o'), ('long agent waits', 'g')):
    row(l, lambda s: '%.1f' % h(TT[s][1][k]))
row('class sum - elapsed', lambda s: '%.4f' % h(sum(TT[s][1][k] for k in ('a:model', 'a:tool', 'a:idle', 'a:waitag', 'o', 'g')) - TT[s][1]['el']))
row('Hours per story', lambda s: '%.1f' % (h(TT[s][1]['el']) / I[s]['st']) if I[s]['st'] else '-')
row('Hours per story w/o waits', lambda s: '%.2f' % (h(TT[s][1]['el'] - TT[s][1]['o'] - TT[s][1]['g']) / I[s]['st']) if I[s]['st'] else '-')
row('API $ (lead/sub)', lambda s: '%s (%s/%s)' % (I[s]['api'], I[s]['lead'], I[s]['sub']))
row('Token-equivalent $', lambda s: I[s]['te'])
row('Subagent $ 1h / 5m', lambda s: '%.1f / %.1f' % (TT[s][1]['d1'], TT[s][1]['d5']))
row('ADVISOR $ pipeline (lead/sub; iterations)', lambda s: '%s (%s/%s; %s)' % (I[s]['adv'], I[s]['advl'], I[s]['advs'], I[s]['advn']))
row('Spawns', lambda s: '%d' % TT[s][1]['n'])
row('Lead calls', lambda s: '%d' % TT[s][1]['calls'])
row('Lead compactions', lambda s: '%d' % TT[s][1]['comp'])
# handoff idle booked as long agent wait: class g records >= 30 min with no agent alive whose step is handoff and record type system
HI = []
for r in rows:
    if r['c'] == 'g' and r['ty'] == 'system' and r['step'] == 'handoff' and r['gap'] > 1800:
        HI.append((r['sp'], r['s'][:8], r['t'], r['gap']))
print('\nhandoff-step system-record long waits > 30 min:', [(a, b, c, round(d / 3600, 2)) for a, b, c, d in HI])
for sp in (325, 327):
    X = TT[sp][0]
    t.newtable(sp, X)
    # ai-dlc-update bucket, not in the sprint total
    u = collections.Counter(); seen = set()
    for r in rows:
        if r['sp'] == sp and r['bk'] == 'ai-dlc-update' and r['c'] != 'x':
            u['el'] += r['gap']; u[r['c'] if r['c'] != 'a' else 'a:' + r['sub']] += r['gap']; u['comp'] += bool(r['cs'])
    for x in usage:
        if x['sp'] == sp and bucket.get(x['s']) == 'ai-dlc-update' and (x['u'], x['mid']) not in seen:
            seen.add((x['u'], x['mid'])); u['calls'] += 1
    ub = {s[:8] for s, b in bucket.items() if b == 'ai-dlc-update'}
    for s_ in spw:
        if s_['sprint'] == sp and s_['sess'] in ub and s_['unit'] in units:
            u['n'] += 1; u['d1'] += t.usd(units[s_['unit']]['tok'], t.P); u['d5'] += t.usd(units[s_['unit']]['tok'], t.P5)
    print(f"| update sessions (NOT in TOTAL) | {h(u['el']):.1f} | {h(u['a:model']+u['a:tool']):.1f} | {h(u['a:idle']):.1f} | {h(u['a:waitag']):.1f} | {h(u['o']):.1f} | {h(u['g']):.1f} | {u['n']} | {u['d1']:.1f} / {u['d5']:.1f} | {u['calls']} | {u['comp']} |")
    print('other steps composition:', {k: round(v / 3600, 2) for k, v in collections.Counter({r['step']: 0 for r in []}).items()})
    oc = collections.Counter();
    for r in rows:
        if r['sp'] == sp and r['bk'] == 'pipeline' and r['c'] != 'x' and t.rowof(r['step']) in ('other steps', 'route/handoff/pre-step'):
            oc[r['step']] += r['gap']
    print('other/route composition h:', {k: round(v / 3600, 2) for k, v in oc.most_common()})
    hi = sum(d for a, b, c, d in HI if a == sp)
    c = TT[sp][1]
    print(f"s{sp} with handoff idle out: elapsed {h(c['el']-hi):.1f} h | long agent wait {h(c['g']-hi):.1f} h | operator {h(c['o']):.1f} h | active(a) {h(c['el']-c['o']-c['g']):.1f} h")
# overnight split of s327 operator wait: local UTC-5, night = 23:00-07:00 local = 04:00-12:00 UTC
night = day = 0.0
for r in rows:
    if r['sp'] == 327 and r['bk'] == 'pipeline' and r['c'] == 'o':
        b = T(r['t']); a = b - r['gap']
        d0 = int(a // 86400)
        n = sum(max(0, min(b, d * 86400 + 12 * 3600) - max(a, d * 86400 + 4 * 3600)) for d in range(d0, int(b // 86400) + 1))
        night += n; day += (b - a) - n
print('s327 operator wait in 23:00-07:00 local %.1f h, outside %.1f h' % (night / 3600, day / 3600))
