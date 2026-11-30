import json,collections,re
f='/Users/n8/git/graph/_bmad-output/implementation-artifacts/gate-metrics.jsonl'
rows=[]
for l in open(f):
    l=l.strip()
    if l:
        try: rows.append(json.loads(l))
        except: pass
sel=[r for r in rows if r.get('sprint') in (321,322,323,324) and r.get('gate')!='implementation']
c=collections.Counter()
for r in sel:
    c[(r['sprint'],r['gate'],str(r.get('evidence'))[:14])]+=1
for k in sorted(c): print(k,c[k])
print('total tok_slice by gate (max per check)')
tk=collections.defaultdict(dict)
for r in sel:
    k=(r['sprint'],r['gate']); tk[k][r['check']]=max(tk[k].get(r['check'],0),r.get('tok_slice') or 0)
for k in sorted(tk): print(k,sum(tk[k].values()),len(tk[k]))
