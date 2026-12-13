import csv,collections
R=[r for r in csv.DictReader(open('../out/steps.csv')) if r['sprint'] in('325','326')]
for sp in ('325','326'):
    print('== sprint',sp)
    for r in R:
        if r['sprint']!=sp: continue
        mc={k[5:-6]:int(float(v)) for k,v in r.items() if k.startswith('lead_') and k.endswith('_calls') and float(v or 0)>0}
        print(r['bucket'].ljust(30),r['step'].ljust(20),'act %5.2f aw %5.2f ow %5.2f el %6.2f subact %5.2f'%(float(r['active_h']),float(r['agent_wait_h']),float(r['op_wait_h']),float(r['elapsed_h']),float(r['sub_active_h'])),mc)
