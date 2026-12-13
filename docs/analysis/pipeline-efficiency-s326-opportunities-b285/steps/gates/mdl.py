import csv
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
for r in csv.DictReader(open(O+'steps.csv')):
    if r['sprint'] in('323','324','325','326') and r['step'] in ('gate-validation[implementation]',):
        print(r['sprint'],{k[5:-6]:int(float(v)) for k,v in r.items() if k.startswith('lead_') and k.endswith('_calls') and float(v)>0}, 'sub_h',r['sub_active_h'])
