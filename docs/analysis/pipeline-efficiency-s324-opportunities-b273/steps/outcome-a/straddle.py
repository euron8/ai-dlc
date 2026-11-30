import json, sys, collections
d = collections.defaultdict(lambda: collections.defaultdict(lambda: [None, None, 0]))
for l in open(sys.argv[1] + '/segs.jsonl'):
    r = json.loads(l)
    if r['kind'] != 'lead':
        continue
    e = d[r['sess']][r['sprint']]
    e[2] += 1
    if e[0] is None or r['first'] < e[0]:
        e[0] = r['first']
    if e[1] is None or r['last'] > e[1]:
        e[1] = r['last']
for s, v in d.items():
    if 324 in v and len(v) > 1:
        print(s[:8], {k: (x[0][:16], x[1][:16], x[2]) for k, x in sorted(v.items())})
print('--- 6192971c 666051b8 a8a5d24b c0afdac6 e56cbcad b650149b 64926214')
for s, v in d.items():
    if s[:8] in ('6192971c', '666051b8', 'a8a5d24b', 'c0afdac6', 'e56cbcad', 'b650149b', '64926214'):
        print(s[:8], {k: (x[0][:16], x[1][:16], x[2]) for k, x in sorted(v.items())})
