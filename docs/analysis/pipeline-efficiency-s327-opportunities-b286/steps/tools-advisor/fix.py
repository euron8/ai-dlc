import json, collections, os, re, runpy, io, contextlib, datetime as dt, statistics as st
D = os.path.dirname(os.path.abspath(__file__)); S = os.path.dirname(D)
C = [json.loads(l) for l in open(D + '/consults.jsonl')]
ok = [c for c in C if not c['lead'] and c['e'] and not c['err']]
cls = lambda c: c['line'].split()[1] if c['line'] else None
DROP = re.compile(r'\b(drop\w*|regrad\w*|downgrad\w*|narrow\w*|withdr\w*|remov\w*|demot\w*|upgrad\w*|adding (a|the)?\s*(second|new)? ?(finding|minor|major)|added the F)', re.I)
for seat in ('adversary', 'tea', 'architect', 'remediator'):
    l = [c for c in ok if c['seat'] == seat and cls(c) == 'adjusted']
    h = [c for c in l if DROP.search(c['line'])]
    print('adjusted', seat, len(l), 'with drop/regrade/narrow/add word', len(h))
    with open(D + '/adj_%s.txt' % seat, 'w') as f:
        for c in h: f.write(c['line'][28:190] + '\n')
# first vs later consult per unit
U = collections.defaultdict(list)
for c in ok: U[c['unit']].append(c)
T = collections.defaultdict(collections.Counter)
for u, l in U.items():
    l.sort(key=lambda c: c['s'])
    if len(l) < 2: T[(l[0]['seat'], 'only')][cls(l[0])] += 1; continue
    T[(l[0]['seat'], 'first-of-2+')][cls(l[0])] += 1
    for c in l[1:]: T[(c['seat'], 'later')][cls(c)] += 1
for k, v in sorted(T.items()):
    if k[0] in ('adversary', 'remediator', 'tea', 'architect'): print(k, dict(v), sum(v.values()))
mids = {u: sorted(l, key=lambda c: c['s']) for u, l in U.items()}
first = [l[0] for l in mids.values() if len(l) >= 2]
P = (4, 20)
usd = lambda c: sum(i['input_tokens'] * P[0] + i['output_tokens'] * P[1] for i in c['iters'] or []) / 1e6
print('first-of-2+ n', len(first), '$', round(sum(map(usd, first)), 1), 'agent-h', round(sum(c['e'] - c['s'] for c in first) / 3600, 2))
ids = {c['id'] for c in first}
src = open(D + '/c_wall.py').read().replace("ok = [c for c in C if c['e'] and not c['err']]", "ok = [c for c in C if c['e'] and not c['err'] and c['id'] not in IDS]")
exec(compile(src, 'w', 'exec'), {'__file__': D + '/c_wall.py', 'IDS': ids})
import random; random.seed(1)
pre = [c['line'][28:200] for c in first if cls(c) == 'adjusted']
open(D + '/first_adj.txt', 'w').write('\n'.join(random.sample(pre, min(20, len(pre)))))
print('first adjusted', len(pre), 'with drop word', sum(bool(DROP.search(x)) for x in pre))
