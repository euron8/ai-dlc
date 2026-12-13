import csv
P={'opus':(4,20,0.2,8,5),'sonnet':(2,10,0.2,4,2.5)}
tot=[0,0]
for r in csv.DictReader(open('/private/tmp/claude-501/s/585330788598/scratchpad/out/steps.csv')):
    if r['sprint']!='326' or r['bucket']!='pipeline': continue
    c1=c5=0;calls=0
    for f,(i,o,cr,w1,w5) in P.items():
        g=lambda k: float(r.get('lead_%s_%s'%(f,k)) or 0)
        calls+=g('calls')
        c1+=(g('in')*i+g('out')*o+g('cr')*cr+g('cw1h')*w1+g('cw5m')*w5)/1e6
        c5+=(g('in')*i+g('out')*o+g('cr')*cr+(g('cw1h')+g('cw5m'))*w5)/1e6
    print('%-34s calls=%5.0f lead$ 1h=%6.1f 5m=%6.1f'%(r['step'],calls,c1,c5))
    tot[0]+=c1;tot[1]+=c5
print(tot)
