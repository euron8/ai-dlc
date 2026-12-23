import json,sys
out='/private/tmp/claude-501/s/993211726063/scratchpad/operator-asks.qTks0G'
a=json.load(open(out+'/asks.json'))
ex=[x for x in a if x['r_t'] and not x['err']]
L=[]
for i,x in enumerate(ex):
    L.append('\n=== A%d %s %s -> %s %s'%(i+1,x['sess'],x['t'][5:19],x['r_t'][5:19],x['id'][-6:]))
    for k,q in enumerate(x['input']['questions']):
        L.append(' Q%d [%s] %s'%(k+1,q.get('header'),q['question'][:620]))
        for o in q['options']: L.append('    - %s :: %s'%(o.get('label'),o.get('description','')[:170]))
    t=x['tur'] if isinstance(x['tur'],dict) else {}
    if t.get('answers'):
        for v in t['answers'].values(): L.append(' ANS: '+str(v)[:500])
    else: L.append(' RES: '+str(x['res'])[:900])
    if t.get('annotations'): L.append(' NOTES: '+str(t['annotations'])[:600])
open(out+'/view.txt','w').write('\n'.join(L))
print(len('\n'.join(L)))
