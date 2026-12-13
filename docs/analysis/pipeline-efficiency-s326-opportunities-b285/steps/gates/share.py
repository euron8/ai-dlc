import csv,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
tot=collections.Counter(); gv=collections.Counter(); act=collections.Counter(); gact=collections.Counter()
for r in csv.DictReader(open(O+'steps.csv')):
    s=int(r['sprint'])
    if s not in (323,324,325,326): continue
    c=sum(float(r[k]) for k in r if k.startswith('lead_') and k.endswith('_calls'))
    tot[s]+=c; act[s]+=float(r['active_h'])
    if r['step'].startswith('gate-validation'): gv[s]+=c; gact[s]+=float(r['active_h'])
for s in sorted(tot): print(s,'lead calls total',int(tot[s]),'in gate-validation*',int(gv[s]),round(100*gv[s]/tot[s]),'%; active h total',round(act[s],1),'gate',round(gact[s],1))
