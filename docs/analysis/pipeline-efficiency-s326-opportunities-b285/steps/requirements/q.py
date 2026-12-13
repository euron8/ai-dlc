import csv
r=list(csv.DictReader(open('/private/tmp/claude-501/s/585330788598/scratchpad/out/steps.csv')))
for x in r:
    if x['sprint'] in('323','324','325','326') and ('requirements' in x['step'] or 'discovery' in x['step'] or x['step'].startswith('gate')):
        print(x['sprint'],x['bucket'],x['step'],x['active_h'],x['agent_wait_h'],x['elapsed_h'],x['humans'],x['op_wait_h'],x['sub_active_h'])
