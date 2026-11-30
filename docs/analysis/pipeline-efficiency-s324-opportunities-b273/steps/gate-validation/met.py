import json,collections
f='/Users/n8/git/graph/_bmad-output/implementation-artifacts/gate-metrics.jsonl'
rows=[]
for l in open(f):
    l=l.strip()
    if not l: continue
    try: rows.append(json.loads(l))
    except: pass
print(len(rows), collections.Counter(r.get('sprint') for r in rows).most_common(8))
print(rows[-1])
sel=[r for r in rows if r.get('sprint') in (321,322,323,324)]
print('gates',sorted(collections.Counter((r['sprint'],r['gate']) for r in sel).items()))
c=collections.defaultdict(lambda:collections.defaultdict(collections.Counter))
for r in sel:
    c[r['check']][r['sprint']][r['verdict']]+=1
print('check | per sprint verdict counts')
for k in sorted(c,key=lambda x:(len(x),x)):
    print(k,{s:dict(v) for s,v in sorted(c[k].items())})
