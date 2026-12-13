import json,collections
for sp in (324,325,326):
    print("== sprint",sp)
    for l in open('segs.jsonl'):
        d=json.loads(l)
        if d.get('sprint')==sp and 'sprint-review' in d['step']:
            print({k:(round(v,1) if isinstance(v,float) else v) for k,v in d.items() if k not in('tok',)})
    c=collections.defaultdict(lambda:[0,0,0.0,0.0])
    for l in open('spawns.jsonl'):
        d=json.loads(l)
        if d['sprint']==sp and 'sprint-review' in d['step']:
            k=(d['step'],d['role']); c[k][0]+=1;c[k][1]+=d['minutes'];c[k][2]+=d['usd']
    for k,v in sorted(c.items()): print(k,v[0],round(v[1],1),round(v[2],1))
