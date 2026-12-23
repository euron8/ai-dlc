import json, collections, os
D = os.path.dirname(os.path.abspath(__file__))
C = [json.loads(l) for l in open(D + '/consults.jsonl') ]
# hand judgement of the 124 caught lines (index order of caught.txt): U = underived/unchecked claim only, M = record mechanics only, else S
U = [0,18,22,23,25,31,38,39,41,43,46,61,72,75,81,86,89,93,96,100,101,110,111,115,122]
M = [30,40,44,53,58,59,60,63,66,68,70,71,73,74,79,80,84,88,91,105,114]
rows = sorted([c for c in C if c['line'] and c['line'].split()[1] == 'caught'], key=lambda c: (c['seat'], c['s']))
J = collections.defaultdict(collections.Counter)
for i, c in enumerate(rows):
    J[c['seat']]['U' if i in U else 'M' if i in M else 'S'] += 1
for k, v in J.items():
    print(k, dict(v))
print('total', dict(sum((v for v in J.values()), collections.Counter())))
# does a consult get followed by an Edit of a file the agent had ALREADY written before the consult?
MUT = ('Write', 'Edit', 'MultiEdit')
byunit = collections.defaultdict(list)
for l in open(D + '/calls.jsonl'):
    d = json.loads(l)
    if d['name'] in MUT and d['e'] and not d['err']:
        byunit[d['unit']].append((d['s'], d['fp']))
res = collections.defaultdict(lambda: [0, 0, 0])
for c in C:
    if c['lead'] or not c['line']: continue
    nxt = min([x['s'] for x in C if x['unit'] == c['unit'] and x['s'] > c['s']] or [9e12])
    before = {f for t, f in byunit[c['unit']] if t < c['s']}
    after = {f for t, f in byunit[c['unit']] if c['e'] < t < nxt}
    k = (c['seat'] if c['seat'] in ('adversary', 'remediator', 'tea') else 'other', c['line'].split()[1])
    r = res[k]; r[0] += 1; r[1] += bool(before); r[2] += bool(before & after)
print('seat,class: n, had written before, then re-edited that same file')
for k, v in sorted(res.items()):
    print(k, v)
