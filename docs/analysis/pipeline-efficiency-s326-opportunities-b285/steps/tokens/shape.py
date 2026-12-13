import json, collections
for s in (325,326):
    seen=set()
    for l in open(f's{s}.jsonl'):
        r=json.loads(l)
        if r.get('missing') or not r['calls']: continue
        k=r['role']
        if k in seen: continue
        seen.add(k)
        c=r['calls'][0]
        print(s,k,r['model'],'F0',c[1]+c[2]+c[3],'cw0',c[2],'cr0',c[3],'comp',json.dumps(r['comp'])[:300])
