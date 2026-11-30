import json, sys, collections
out = sys.argv[1]
first = {}
last = {}
for l in open(out + '/segs.jsonl'):
    r = json.loads(l)
    if r['sprint'] != 324:
        continue
    k = (r['kind'], r['step'])
    f, la = r['first'], r['last']
    if k not in first or f < first[k]:
        first[k] = f
    if k not in last or la > last[k]:
        last[k] = la
for k in sorted(first):
    if k[1] in ('implementation', 'gate-validation[implementation]', 'pre-step', 'stories-test-strategy', 'architecture', 'requirements'):
        print(k, first[k][:19], last[k][:19])
