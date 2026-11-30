import json,sys,collections
out=sys.argv[1]
d=collections.defaultdict(set)
k=collections.Counter()
for l in open(out+'/segs.jsonl'):
    r=json.loads(l); k[(r['sprint'],r['kind'])]+=1
    if r['kind']=='lead': d[r['sprint']].add(r['sess'])
for s in (322,323,324): print(s,len(d[s]),sorted(x[:8] for x in d[s]))
print({kk:v for kk,v in k.items() if kk[0]>=323})
