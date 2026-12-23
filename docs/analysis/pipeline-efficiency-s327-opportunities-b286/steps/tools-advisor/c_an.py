import json, collections, os, statistics as st
D = os.path.dirname(os.path.abspath(__file__))
C = [json.loads(l) for l in open(D + '/consults.jsonl')]
P = {'opus': (4, 20), 'sonnet': (2, 10), 'haiku': (.1, .5), 'fable': (10, 50)}
def usd(c):
    s = 0
    for i in c['iters'] or []:
        m = i.get('model', '')
        f = next((k for k in P if k in m), 'opus')
        s += i['input_tokens'] * P[f][0] / 1e6 + i['output_tokens'] * P[f][1] / 1e6
    return s
def cls(c):
    return c['line'].split()[1] if c['line'] else None
def status(c):
    if c['e'] is None: return 'noresult'
    return 'error' if c['err'] else 'success'
T = collections.defaultdict(list)
for c in C:
    T['lead' if c['lead'] else c['seat']].append(c)
print('models', collections.Counter(i.get('model') for c in C for i in (c['iters'] or [])))
# a message may carry >1 consult; price each message once
mids = collections.Counter(c['mid'] for c in C if c['iters'])
print('msgs with >1 consult', sum(1 for v in mids.values() if v > 1))
def agg(rows, label):
    ok = [c for c in rows if status(c) == 'success']
    er = [c for c in rows if status(c) == 'error']
    nr = [c for c in rows if status(c) == 'noresult']
    seen = set(); d = 0; priced = 0
    for c in rows:
        if c['mid'] in seen or not c['iters']: continue
        seen.add(c['mid']); d += usd(c); priced += len(c['iters'])
    secs = [c['e'] - c['s'] for c in ok]
    esecs = [c['e'] - c['s'] for c in er]
    k = collections.Counter(cls(c) for c in ok)
    print('%-22s n=%d ok=%d err=%d nores=%d lined=%d C=%d A=%d F=%d I=%d | $%.1f iters=%d $/ok=%.2f | ok-s sum %.0f med %.0f | err-s sum %.0f' % (
        label, len(rows), len(ok), len(er), len(nr), sum(v for x, v in k.items() if x), k['caught'], k['adjusted'], k['confirmed'], k['ignored'],
        d, priced, d / max(len(ok), 1), sum(secs), st.median(secs) if secs else 0, sum(esecs)))
for s, rows in sorted(T.items(), key=lambda x: -len(x[1])):
    agg(rows, s)
agg([c for c in C if not c['lead']], 'ALL-SUB')
agg(C, 'ALL')
print('errcodes', collections.Counter((c['seat'], str(c['ecode'])[:60]) for c in C if c['err']).most_common(12))
print('rtype', collections.Counter(c['rtype'] for c in C))
print('advice chars for ok', collections.Counter(bool(c['advice']) for c in C if status(c) == 'success'))
print('noresult by seat+last', collections.Counter((c['seat'], c['last']) for c in C if status(c) == 'noresult').most_common(8))
# position: first vs later consult per unit
U = collections.defaultdict(list)
for c in C:
    if not c['lead'] and status(c) == 'success': U[c['unit']].append(c)
pos = collections.defaultdict(collections.Counter)
for u, rows in U.items():
    rows.sort(key=lambda c: c['s'])
    for i, c in enumerate(rows):
        key = (c['seat'] if c['seat'] in ('adversary', 'remediator', 'tea', 'architect') else 'other', 'pre-write' if c['muts_before'] == 0 else 'post-write')
        pos[key][cls(c)] += 1
for k, v in sorted(pos.items()):
    print(k, dict(v))
