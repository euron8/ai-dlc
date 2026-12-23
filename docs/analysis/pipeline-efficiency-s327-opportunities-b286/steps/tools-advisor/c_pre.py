import runpy, collections, os
D = os.path.dirname(os.path.abspath(__file__))
import io, contextlib
with contextlib.redirect_stdout(io.StringIO()):
    g = runpy.run_path(D + '/c_an.py')
C, usd, st_, cls = g['C'], g['usd'], g['status'], g['cls']
ok = [c for c in C if not c['lead'] and st_(c) == 'success']
U = collections.defaultdict(list)
for c in ok: U[c['unit']].append(c)
T = collections.defaultdict(collections.Counter)
for u, l in U.items():
    post = any(c['muts_before'] > 0 for c in l)
    for c in l:
        if c['muts_before'] == 0:
            r = T[c['seat']]; r['pre'] += 1; r['usd'] += usd(c); r['s'] += c['e'] - c['s']; r['also_post'] += post
            if post: r['usd_cut'] += usd(c); r['s_cut'] += c['e'] - c['s']
            r['caught'] += cls(c) == 'caught'
    T[l[0]['seat']]['units'] += 1
    T[l[0]['seat']]['ge3'] += len(l) >= 3
for s, r in T.items():
    print(s, {k: round(v, 1) for k, v in r.items()})
tot = collections.Counter()
for r in T.values(): tot.update(r)
print('ALL', {k: round(v, 1) for k, v in tot.items()})
import json
ids = {c['id'] for c in ok if c['muts_before'] == 0 and any(x['muts_before'] > 0 for x in U[c['unit']])}
src = open(D + '/c_wall.py').read().replace("ok = [c for c in C if c['e'] and not c['err']]", "ok = [c for c in C if c['e'] and not c['err'] and c['id'] not in IDS]")
for label, s in (('all consults', set()), ('without pre-write-of-two', ids)):
    print(label); exec(compile(src, 'w', 'exec'), {'__file__': D + '/c_wall.py', 'IDS': s})
