import json, collections, os, datetime as dt
D = os.path.dirname(os.path.abspath(__file__))
S = os.path.dirname(D)
def ts(s): return dt.datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
C = [json.loads(l) for l in open(D + '/consults.jsonl')]
sp = [json.loads(l) for l in open(S + '/out/spawns.jsonl')]
sp = [x for x in sp if x.get('sprint') == 327 and x.get('start') and x.get('end')]
A = {x['unit']: (ts(x['start']), ts(x['end']), x) for x in sp}
ok = [c for c in C if c['e'] and not c['err']]
ci = collections.defaultdict(list)
for c in ok:
    if not c['lead']: ci[c['unit']].append((c['s'], c['e'], c['seat']))
# sweep: wall where every alive subagent is inside a consult
ev = []
for u, (a, b, x) in A.items():
    ev += [(a, 'a', u), (b, 'b', u)]
for u, l in ci.items():
    for s, e, seat in l:
        ev += [(s, 'c', u), (e, 'd', u)]
ev.sort(key=lambda z: z[0])
alive = set(); inc = collections.Counter(); prev = None; wall = 0; by = collections.Counter(); solo = 0
for t, k, u in ev:
    if prev is not None and alive:
        inn = [x for x in alive if inc[x] > 0]
        if inn and len(inn) == len(alive):
            wall += t - prev
            for x in inn: by[A[x][2]['role']] += (t - prev) / len(inn)
    prev = t
    if k == 'a': alive.add(u)
    elif k == 'b': alive.discard(u)
    elif k == 'c': inc[u] += 1
    else: inc[u] -= 1
print('spawns s327', len(A), 'consult units in spawns', sum(1 for u in ci if u in A), 'of', len(ci))
print('wall h every-alive-subagent-in-consult', round(wall / 3600, 2), {k: round(v / 3600, 2) for k, v in by.most_common()})
# lead consults with no subagent alive
iv = sorted((a, b) for a, b, x in A.values())
def overlap(s, e):
    cur = s; cov = 0
    for a, b in iv:
        a2, b2 = max(a, cur), min(b, e)
        if b2 > a2: cov += b2 - a2; cur = b2
    return cov
L = [c for c in ok if c['lead']]
solo = sum((c['e'] - c['s']) - overlap(c['s'], c['e']) for c in L)
print('lead ok consults', len(L), 'total s', round(sum(c['e'] - c['s'] for c in L)), 'no-agent-alive s', round(solo))
