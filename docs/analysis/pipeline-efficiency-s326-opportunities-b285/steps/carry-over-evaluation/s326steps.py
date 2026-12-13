import json,collections
exec(open('rounds.py').read().split("print('== spawns")[0])
rows=[s for s in sp if s['sprint']==326]
agg=collections.defaultdict(lambda:[0,0.0,0.0,0.0])
for s in rows:
    a=b=0
    for k,d in U[s['unit']].items():
        f=fam(k.split('|',1)[1]); a+=usd(d,P,f); b+=usd(d,P5,f)
    o=agg[s['step']]; o[0]+=1;o[1]+=s['minutes'];o[2]+=a;o[3]+=b
for k,v in sorted(agg.items()): print('%-40s n=%3d min=%6.0f 1h=%7.1f 5m=%7.1f'%((k,)+tuple(v)))
print(len(rows))
bi=[s for s in rows if s['step'].startswith('bug-investigation') or s['step'].startswith('gate-validation[bug')]
bi.sort(key=lambda s:s['start'])
for s in bi: print(s['start'][5:19],s['end'][11:19],s['role'],s['model_ran'],'%.1f'%s['minutes'],'%.2f'%s['usd'],s['step'][:12],s['description'][:70])
