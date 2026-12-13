import json
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
for x in sorted(sp,key=lambda x:x['start']):
    if '2026-12-04T06:07'<=x['start']<='2026-12-04T14:02' or ('2026-12-03T07:09'<=x['start']<='2026-12-04T06:00' and x['sprint']==325):
        print(x['start'][5:16],x['step'],x['role'],round(x['usd'],2),x['description'][:50])
sg=[json.loads(l) for l in open(O+'segs.jsonl')]
for x in sorted(sg,key=lambda x:x['first']):
    if x['sprint']==325 and '2026-12-03T04'<=x['first']<='2026-12-04T21':
        print('SEG',x['kind'],x['step'],x['first'][5:16],x['last'][5:16],'act_h %.2f op %.2f aw %.2f comp %d hum %d'%(x['active']/3600,x['op_wait']/3600,x['agent_wait']/3600,x['compactions'],x['humans']))
