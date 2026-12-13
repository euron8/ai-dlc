import json,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
cl=[json.loads(l) for l in open(O+'classes.jsonl')]
for s in (323,324,325):
    c=collections.defaultdict(lambda:[0,0,0.0])
    for x in cl:
        if x['sprint']==s and x['step']=='stories-test-strategy' and x['kind']=='lead':
            a=c[x['cls']];a[0]+=x['calls'];a[1]+=1;a[2]+=x['active']/60
    print('s%d lead active min by class (calls, rows, active_min):'%s, 'total calls',sum(v[0] for v in c.values()),'total min %.0f'%sum(v[2] for v in c.values()))
    for k,v in sorted(c.items(),key=lambda t:-t[1][2])[:8]: print('   %-18s calls=%4d min=%6.1f'%(k,v[0],v[2]))
# lead model cost
import csv
for r in csv.DictReader(open(O+'steps.csv')):
    if r['step']=='stories-test-strategy' and r['sprint'] in('323','324','325'):
        print(r['sprint'],'elapsed',r['elapsed_h'],'active',r['active_h'],'agent_wait',r['agent_wait_h'],'op_wait',r['op_wait_h'],'comp',r['compactions'],'humans',r['humans'],'sub_active_h',r['sub_active_h'],'lead_tool_kb',r['lead_tool_kb'],'lead calls',{k:r[k] for k in r if k.startswith('lead_') and k.endswith('_calls') and r[k] not in('','0')})
