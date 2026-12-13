import json,datetime
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
P=lambda s:datetime.datetime.strptime(s[:19],'%Y-%m-%dT%H:%M:%S')
def run(lo,hi,label):
    r=sorted([(P(x['start']),P(x['end'])) for x in sp if x['sprint']==325 and lo<=x['start']<=hi and x['step'] in('stories-test-strategy','route-fresh-start')])
    u=[];
    for a,b in r:
        if u and a<=u[-1][1]: u[-1][1]=max(u[-1][1],b)
        else: u.append([a,b])
    busy=sum((b-a).total_seconds() for a,b in u)/60
    gaps=[(u[i+1][0]-u[i][1]).total_seconds()/60 for i in range(len(u)-1)]
    print(label,'window %s-%s = %.0f min; spawn-busy union %.0f min; inter-round gaps %s (sum %.0f)'%(u[0][0].strftime('%H:%M'),u[-1][1].strftime('%H:%M'),(u[-1][1]-u[0][0]).total_seconds()/60,busy,[round(g) for g in gaps],sum(gaps)))
run('2026-12-03T04:00','2026-12-03T08:00','12-03 stories rounds through p1')
run('2026-12-04T13:20','2026-12-04T14:00','12-04 p2')
run('2026-12-04T14:00','2026-12-04T15:10','12-04 strategy')
