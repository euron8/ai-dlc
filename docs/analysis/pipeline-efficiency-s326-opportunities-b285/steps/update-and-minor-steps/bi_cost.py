import sys,csv,os
sys.path.insert(0,'/Users/n8/git/ai-dlc-285-efficiency/docs/analysis/pipeline-efficiency-s317-s320/scripts')
import roll
OUT='/private/tmp/claude-501/s/585330788598/scratchpad/out'
rows=list(csv.DictReader(open(OUT+'/steps.csv')))
roll.derive_constants(OUT,rows)
HM=roll.hosted_mix(rows,'lead')
for r in rows:
    if r['sprint']=='326' and 'bug-investigation' in r['step']:
        n=326; mix=dict(HM[n])
        print(r['bucket'],r['step'],'active_h',r['active_h'],'aw',r['agent_wait_h'],'op',r['op_wait_h'],'el',r['elapsed_h'],'cmp',r['compactions'],'humans',r['humans'])
        print('  lead calls',{k[5:-6]:r[k] for k in r if k.startswith('lead_') and k.endswith('_calls') and r[k] not in('0','0.0')},'sub_active_h',r['sub_active_h'],'sub calls',{k[4:-6]:r[k] for k in r if k.startswith('sub_') and k.endswith('_calls') and r[k] not in('0','0.0')})
        for lab,pr,tier in (('tiered',roll.P,None),('5m',roll.P5,False),('1h',roll.P,False)):
            print('  ',lab,'lead $%.1f sub $%.1f'%(roll.usd(r,'lead',prices=pr,tier=tier),roll.usd(r,'sub',prices=pr,tier=tier)))
