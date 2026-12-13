import json,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
for l in open(O+'segs.jsonl'):
    x=json.loads(l)
    if x['sprint'] in(323,324,325) and x['step']=='requirements' and x.get('kind')=='lead':
        print(x['unit'][:8],x['first'],x['last'],round(x['active']/60,1),round(x['op_wait']/60,1),round(x['agent_wait']/60,1),x['reads'],x['compactions'],x['humans'])
cl=collections.defaultdict(lambda:[0,0])
for l in open(O+'classes.jsonl'):
    x=json.loads(l)
    if x['step']=='requirements' and x['sprint'] in (323,324,325) and x.get('kind')=='lead':
        cl[(x['sprint'],x['cls'])][0]+=x['active']/60; cl[(x['sprint'],x['cls'])][1]+=x['calls']
for s in (323,324,325):
    print(s,{k[1]:(round(v[0],1),int(v[1])) for k,v in cl.items() if k[0]==s})
