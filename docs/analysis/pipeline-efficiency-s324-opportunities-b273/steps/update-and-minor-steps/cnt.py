import json,os,collections
D=os.path.dirname(os.path.abspath(__file__))
rows=json.load(open(D+'/rows.json')); R={r['unit'][:8]:r for r in json.load(open(D+'/sess.json'))}
c=collections.Counter(); n=0
for r in rows:
    if r['name']<'P04': continue
    n+=1
    for s in r['sessions']:
        for k,v in R[s]['pull'].items(): c[k]+=v
print('driver pulls',n,{k:v for k,v in c.items() if k in('resolve','gate','dry-run','apply','finish','deliver','merge','record','pr-body')})
print('apply>=2 in pulls:',sum(1 for r in rows if r['name']>='P04' and sum(R[s]['pull'].get('apply',0) for s in r['sessions'])>=2))
print('dry-run pulls:',sum(1 for r in rows if r['name']>='P04' and sum(R[s]['pull'].get('dry-run',0) for s in r['sessions'])>=1))
