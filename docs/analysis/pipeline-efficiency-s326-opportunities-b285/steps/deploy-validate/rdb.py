import json,sys,collections
f,t0,t1=sys.argv[1:4]
use={}
tot=collections.Counter(); n=collections.Counter()
for l in open(f):
    try:d=json.loads(l)
    except: continue
    ts=d.get('timestamp','')
    m=d.get('message') or {};c=m.get('content')
    if not isinstance(c,list): continue
    for b in c:
        if not isinstance(b,dict):continue
        if b.get('type')=='tool_use' and b['name']=='Read': use[b['id']]=(ts,b['input'].get('file_path',''))
        elif b.get('type')=='tool_result' and b.get('tool_use_id') in use and not b.get('is_error'):
            u=use[b['tool_use_id']]
            if not(t0<=u[0][:16]<=t1):continue
            cc=b.get('content')
            if isinstance(cc,list): cc=' '.join(x.get('text','') for x in cc if isinstance(x,dict))
            k=u[1].split('/')[-1]
            tot[k]+=len(str(cc));n[k]+=1
for k,v in tot.most_common(8): print(n[k],v,k)
