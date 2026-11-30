import json,collections
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
segs=[json.loads(l) for l in open(O+'segs.jsonl')]
cl=[json.loads(l) for l in open(O+'classes.jsonl')]
for s in (321,322,323,324):
    print('== sprint',s,'lead segs, step requirements')
    for x in segs:
        if x['sprint']==s and x['step']=='requirements' and x['kind']=='lead':
            print(x['first'][5:16],x['last'][5:16],'act=%.0fs opw=%.0fs agw=%.0fs hum=%d comp=%d lines=%d sess=%s'%(x['active'],x['op_wait'],x['agent_wait'],x['humans'],x['compactions'],x['lines'],x['sess'][:8]))
    d=collections.defaultdict(lambda:[0,0,0])
    for x in cl:
        if x['sprint']==s and x['step']=='requirements' and x['kind']=='lead':
            d[x['cls']][0]+=x['active'];d[x['cls']][1]+=x['gap'];d[x['cls']][2]+=x['calls']
    for k,v in sorted(d.items(),key=lambda kv:-kv[1][0]):
        print('  cls %-22s active=%6.1fm gap=%6.1fm calls=%d'%(k,v[0]/60,v[1]/60,v[2]))
