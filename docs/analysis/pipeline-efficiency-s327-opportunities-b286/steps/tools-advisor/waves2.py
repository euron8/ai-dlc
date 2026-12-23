import json, collections, os, re, datetime as dt, statistics as st
D = os.path.dirname(os.path.abspath(__file__)); S = os.path.dirname(D)
def ts(s): return dt.datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
sp = [json.loads(l) for l in open(S + '/out/spawns.jsonl')]
sp = [x for x in sp if x.get('sprint') == 327 and x.get('start') and x.get('end')]
for x in sp: x['a'], x['b'] = ts(x['start']), ts(x['end'])
sp.sort(key=lambda x: x['a'])
LW = {}
for l in open(D + '/calls.jsonl'):
    c = json.loads(l)
    if not c['lead'] and c['name'] in ('Write', 'Edit') and c['e'] and not c['err']: LW[c['unit']] = max(c['e'], LW.get(c['unit'], 0))
MODE = os.environ.get('END', 'write')
if MODE == 'write':
    for x in sp: x['b'] = LW.get(x['unit'], x['b'])

SERIAL = re.compile(r'fan.?in|serial|lane|sweep', re.I)
def kind(x):
    d = x['description'] or ''
    if x['role'] == 'remediator' or re.search('repair', d, re.I):
        if re.search(r'fan.?in|sweep', d, re.I): return 'fan-in'
        if re.search(r'serial|lane', d, re.I): return 'lane'
        return 'repair-part'
    if re.search('elicit', d, re.I): return 'elicitation'
    if x['role'] == 'adversary': return 'adversarial'
    if re.search('party|seat', d, re.I) or re.match(r'(tea|architect|pm|ux|dev|qa|sm|analyst)[- ]?\d+', d, re.I): return 'party'
    return 'other:' + x['role']
waves = []
last = {}
for x in sp:
    k = (x['sess'], kind(x))
    if kind(x).startswith('other') or kind(x) in ('fan-in', 'lane'): continue
    w = last.get(k)
    if w and x['a'] - w[-1]['a'] <= 150: w.append(x)
    else:
        w = [x]; waves.append(w); last[k] = w
waves = [w for w in waves if len(w) >= 4 and dt.datetime.fromtimestamp(w[0]['a'], dt.timezone.utc).strftime('%d %H:%M') != '13 22:03']
T = collections.defaultdict(list)
for w in waves:
    a = min(x['a'] for x in w); ends = sorted(x['b'] - a for x in w)
    T[kind(w[0])].append({'n': len(w), 'first': ends[0] / 60, 'med': st.median(ends) / 60, 'last': ends[-1] / 60,
                          'tail': (ends[-1] - st.median(ends)) / 60, 'gap2': (ends[-1] - ends[-2]) / 60,
                          'at': dt.datetime.fromtimestamp(a, dt.timezone.utc).strftime('%d %H:%M'), 'step': w[0]['step']})
tot = collections.Counter()
for k, l in T.items():
    s = lambda f: sum(r[f] for r in l)
    print('%-12s waves %d seats %d | sum-h last %.2f med %.2f tail %.2f last-minus-second %.2f | per-wave med min: first %.1f med %.1f last %.1f' % (
        k, len(l), s('n'), s('last') / 60, s('med') / 60, s('tail') / 60, s('gap2') / 60,
        st.median(r['first'] for r in l), st.median(r['med'] for r in l), st.median(r['last'] for r in l)))
    for r in sorted(l, key=lambda r: -r['tail'])[:3]:
        print('    worst', r['at'], r['step'], 'n=%d med %.0f last %.0f min' % (r['n'], r['med'], r['last']))
# serial lane + fan-in after repair waves
for k in ('lane', 'fan-in'):
    l = [x for x in sp if kind(x) == k]
    iv = sorted((x['a'], x['b']) for x in l)
    print(k, 'spawns', len(l), 'agent-h', round(sum(x['b'] - x['a'] for x in l) / 3600, 2), 'med min', round(st.median((x['b'] - x['a']) / 60 for x in l), 1) if l else 0)
# per repair wave: wave wall vs following lane+fan-in wall until next non-repair wave
reps = [w for w in waves if kind(w[0]) == 'repair-part']
others = sorted(min(x['a'] for x in w) for w in waves)
tw = tl = 0
for w in reps:
    a = min(x['a'] for x in w); b = max(x['b'] for x in w)
    nxt = min([o for o in others if o > a] or [9e12])
    tail = [x for x in sp if x['sess'] == w[0]['sess'] and kind(x) in ('lane', 'fan-in') and b - 60 <= x['a'] < min(nxt, b + 5400)]
    u = 0; cur = 0
    for x in sorted(tail, key=lambda x: x['a']):
        s0 = max(x['a'], cur)
        if x['b'] > s0: u += x['b'] - s0; cur = x['b']
    gap_end = max([x['b'] for x in tail] or [b])
    tw += b - a; tl += gap_end - b
    print('repair wave %s %s n=%d wave %.0f min | after: %d lane/fan-in spawns, busy %.0f min, wave-end to last tail end %.0f min' % (
        dt.datetime.fromtimestamp(a, dt.timezone.utc).strftime('%d %H:%M'), w[0]['step'][:28], len(w), (b - a) / 60, len(tail), u / 60, (gap_end - b) / 60))
print('repair waves', len(reps), 'sum wave h', round(tw / 3600, 2), 'sum tail-after h', round(tl / 3600, 2))
