import csv,sys
rows=list(csv.DictReader(open('/private/tmp/claude-501/s/585330788598/scratchpad/out/steps.csv')))
for r in rows:
    if r['sprint'] in('323','324','325','326') and any(k in r['step'] for k in('architecture','ui-direction')):
        print(r['sprint'],r['bucket'],r['step'],'act',r['active_h'],'aw',r['agent_wait_h'],'op',r['op_wait_h'],'el',r['elapsed_h'],'comp',r['compactions'],'hum',r['humans'],'subact',r['sub_active_h'])
