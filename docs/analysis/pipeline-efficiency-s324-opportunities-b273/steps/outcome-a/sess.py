import json, sys
d = set()
for l in open(sys.argv[1] + '/segs.jsonl'):
    r = json.loads(l)
    if r['kind'] == 'lead' and r['sprint'] == 324:
        d.add(r['sess'])
print('\n'.join(sorted(d)))
