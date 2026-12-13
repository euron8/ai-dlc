import csv,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
rows=list(csv.DictReader(open(O+'steps.csv')))
print(len(rows))
tot=collections.defaultdict(lambda:collections.defaultdict(float))
for r in rows:
    if r['sprint'] in ('323','324','325','326'):
        calls=sum(float(r[k]) for k in r if k.startswith('lead_') and k.endswith('_calls'))
        key=(r['sprint'],r['bucket'],r['step'])
        if 'gate' in r['step'] or r['step']=='implementation':
            print(r['sprint'],r['bucket'],r['step'],'active_h',r['active_h'],'wait_h',r['agent_wait_h'],'comp',r['compactions'],'elapsed',r['elapsed_h'],'opw',r['op_wait_h'],'calls',calls,'hum',r['humans'],'sub_h',r['sub_active_h'])
