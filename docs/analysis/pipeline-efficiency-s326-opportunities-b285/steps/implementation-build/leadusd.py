import csv
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
P={'opus':(4,20,0.2,8,5),'sonnet':(2,10,0.2,4,2.5)}
for r in csv.DictReader(open(O+'steps.csv')):
    if r['sprint']!='326' or r['bucket']!='pipeline': continue
    tot=0;calls=0
    for m in('opus','sonnet'):
        c=float(r['lead_%s_calls'%m] or 0); calls+=c
        i=float(r['lead_%s_in'%m] or 0);o=float(r['lead_%s_out'%m] or 0);cr=float(r['lead_%s_cr'%m] or 0)
        w1=float(r['lead_%s_cw1h'%m] or 0);w5=float(r['lead_%s_cw5m'%m] or 0)
        p=P[m]; tot+=(i*p[0]+o*p[1]+cr*p[2]+w1*p[3]+w5*p[4])/1e6
    if calls: print(r['step'].ljust(34),'lead calls %5d  $%6.1f'%(calls,tot))
