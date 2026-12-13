import csv, collections
P = {'opus': (4, 20, 0.2, 8), 'sonnet': (2, 10, 0.2, 4)}
D5 = {'opus': 5, 'sonnet': 2.5}
rows=[r for r in csv.DictReader(open('/private/tmp/claude-501/s/585330788598/scratchpad/out/steps.csv')) if r['sprint']=='326']
tot=collections.Counter(); bystep=collections.defaultdict(lambda:collections.Counter()); bybucket=collections.Counter()
for r in rows:
    for m in ('opus','sonnet'):
        g=lambda k: float(r.get(f'lead_{m}_{k}') or 0)
        calls=g('calls')
        if not calls: continue
        a,b,c,d=P[m]
        cwv=(g('cw1h')*d+g('cw5m')*D5[m])/1e6
        cols={'in':g('in')*a/1e6,'cw':cwv,'cr':g('cr')*c/1e6,'out':g('out')*b/1e6}
        for k,v in cols.items(): tot[(m,k)]+=v; bystep[(r['bucket'],r['step'],m)][k]+=v
        bystep[(r['bucket'],r['step'],m)]['calls']+=calls; bystep[(r['bucket'],r['step'],m)]['crtok']+=g('cr'); bystep[(r['bucket'],r['step'],m)]['n']+=1
        bybucket[r['bucket']]+=sum(cols.values())
print('lead hosted $ by model/component:',{k:round(v,1) for k,v in sorted(tot.items())}, 'sum',round(sum(tot.values()),1))
print('by bucket',{k:round(v,1) for k,v in bybucket.items()})
for k,v in sorted(bystep.items(), key=lambda kv:-(kv[1]['in']+kv[1]['cw']+kv[1]['cr']+kv[1]['out']))[:12]:
    t=v['in']+v['cw']+v['cr']+v['out']
    print(f'{k[0]:9s} {k[1][:34]:34s} {k[2]:6s} ${t:6.1f} calls {int(v["calls"]):5d} cr$ {v["cr"]:5.1f} cw$ {v["cw"]:5.1f} out$ {v["out"]:5.1f} avg ctx {v["crtok"]/v["calls"]/1e3:.0f}K')
# opus->sonnet repricing of lead opus
o={k:tot[('opus',k)] for k in ('in','cw','cr','out')}
# same tokens at sonnet: in 2/4, cw 1/2 (rate halves), cr same table, out half
print('lead opus $%.1f -> at sonnet price: %.1f'%(sum(o.values()), o['in']/2+o['cw']/2+o['cr']+o['out']/2))
