import json,collections
f='/Users/n8/git/graph/_bmad-output/implementation-artifacts/gate-metrics.jsonl'
rows=[]
for l in open(f):
    l=l.strip()
    if l:
        try: rows.append(json.loads(l))
        except: pass
sel=[r for r in rows if r.get('sprint') in (321,322,323,324) and r.get('gate')!='implementation']
c=collections.defaultdict(collections.Counter)
for r in sel:
    ev=str(r.get('evidence'))
    k='ledger' if ev=='ledger' else ('path' if ev.startswith('_bmad-output') else 'prose')
    c[(r['sprint'],r['gate'])][k]+=1
for k in sorted(c): print(k,dict(c[k]))
print(collections.Counter(str(r.get('evidence'))[:8] for r in sel if r['sprint']==324).most_common(6))
print([ (r['check'],r['evidence'][:80]) for r in sel if r['sprint']==324 and r['gate']=='planning'][:6])
