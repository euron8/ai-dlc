import json
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
sg=[json.loads(l) for l in open(O+'segs.jsonl')]
for x in sorted(sg,key=lambda x:x['first']):
    if x['sprint']==325 and x['kind']=='lead' and '2026-12-03T04'<=x['first']<='2026-12-04T21':
        print('SEG',x['step'],x['first'][5:16],x['last'][5:16],'act_h %.2f op %.2f aw %.2f comp %d hum %d'%(x['active']/3600,x['op_wait']/3600,x['agent_wait']/3600,x['compactions'],x['humans']))
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
u=sum(x['usd'] for x in sp if x['sprint']==325 and x['step']=='route-fresh-start' and x['start']>='2026-12-04T13:20' and x['start']<='2026-12-04T14:00')
print('p2 under route-fresh-start $%.2f n=%d'%(u,sum(1 for x in sp if x['sprint']==325 and x['step']=='route-fresh-start' and '2026-12-04T13:20'<=x['start']<='2026-12-04T14:00')))
