import json,collections,sys
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
for s in (323,324,325,326):
    r=[x for x in sp if x['sprint']==s and x['step']=='stories-test-strategy']
    print('== s%d spawns in step: n=%d usd=%.1f minutes=%.0f'%(s,len(r),sum(x['usd'] for x in r),sum(x['minutes'] for x in r)))
    if r:
        print(' first',min(x['start'] for x in r),'last',max(x['end'] for x in r))
    c=collections.defaultdict(lambda:[0,0,0])
    for x in r:
        a=c[x['role']];a[0]+=1;a[1]+=x['usd'];a[2]+=x['minutes']
    for k,v in sorted(c.items(),key=lambda t:-t[1][1]): print('  %-22s n=%3d $%7.1f min=%6.1f'%(k,*v))
    # models
    m=collections.Counter((x['model_ran']) for x in r);print('  models',dict(m))
    # also spawns in any step whose description mentions stor
    o=[x for x in sp if x['sprint']==s and x['step']!='stories-test-strategy' and any(w in x['description'].lower() for w in ('story','stories','strategy','party','elicit'))]
    print('  outside-label story-ish spawns: n=%d $%.1f'%(len(o),sum(x['usd'] for x in o)), collections.Counter(x['step'] for x in o).most_common(4))
sg=[json.loads(l) for l in open(O+'segs.jsonl')]
for s in (323,324,325,326):
    r=[x for x in sg if x['sprint']==s and x['step']=='stories-test-strategy' and x['kind']=='lead']
    print('s%d lead segs n=%d active_h=%.2f op_wait_h=%.2f agent_wait_h=%.2f comp=%d humans=%d'%(s,len(r),sum(x['active'] for x in r)/3600,sum(x['op_wait'] for x in r)/3600,sum(x['agent_wait'] for x in r)/3600,sum(x['compactions'] for x in r),sum(x['humans'] for x in r)), min([x['first'] for x in r] or ['-']), max([x['last'] for x in r] or ['-']))
