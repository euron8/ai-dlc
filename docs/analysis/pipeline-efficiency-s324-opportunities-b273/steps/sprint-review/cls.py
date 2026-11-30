import json,collections
O='../out.efQCR6/'
want={('c0afdac6-1a76-4a0d-88ad-2dc80b39a986','gate-validation[sprint-review]'),('666051b8-2c10-44a4-9995-92e2778e6991','sprint-review'),('666051b8-2c10-44a4-9995-92e2778e6991','gate-validation[sprint-review]'),('666051b8-2c10-44a4-9995-92e2778e6991','implementation')}
agg=collections.defaultdict(lambda:[0,0,0])
for l in open(O+'classes.jsonl'):
    c=json.loads(l)
    if c['sprint']==324 and (c['unit'],c['step']) in want:
        k=(c['unit'][:6],c['step'],c['cls'])
        agg[k][0]+=c['active'];agg[k][1]+=c['gap'];agg[k][2]+=c['calls']
for k,v in sorted(agg.items()): print(k,round(v[0]/60,1),'min active',round(v[1]/60,1),'min gap',v[2],'calls')
# per-sprint step-level class split for s321-323
agg2=collections.defaultdict(lambda:[0,0,0])
for l in open(O+'classes.jsonl'):
    c=json.loads(l)
    if c['sprint'] in(321,322,323) and c['step'] in('sprint-review','gate-validation[sprint-review]') and c['kind']=='lead':
        k=(c['sprint'],c['cls']); agg2[k][0]+=c['active'];agg2[k][1]+=c['gap'];agg2[k][2]+=c['calls']
for k,v in sorted(agg2.items()): print(k,round(v[0]/60,1),round(v[1]/60,1),v[2])
