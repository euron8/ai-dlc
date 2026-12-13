import json,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
d={s:collections.defaultdict(lambda:[0,0.0,0]) for s in(323,324,325)}
for l in open(O+'tools.jsonl'):
    x=json.loads(l)
    if x['step']=='stories-test-strategy' and x['kind']=='lead' and x['sprint'] in d:
        a=d[x['sprint']][x['tool']];a[0]+=1;a[1]+=x['lat'];a[2]+=x['bytes']
for s in d:
    t=sum(v[1] for v in d[s].values())
    print('s%d lead tool calls %d, latency %.1f min, result %.0f KB'%(s,sum(v[0] for v in d[s].values()),t/60,sum(v[2] for v in d[s].values())/1024))
    for k,v in sorted(d[s].items(),key=lambda t:-t[1][1])[:6]: print('   %-16s n=%4d lat_min=%5.1f KB=%6.0f'%(k,v[0],v[1]/60,v[2]/1024))
