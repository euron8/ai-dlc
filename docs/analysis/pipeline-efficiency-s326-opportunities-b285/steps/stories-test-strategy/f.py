import json
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
r=[x for x in sp if x['sprint']==325 and (x['step']=='stories-test-strategy' or (x['step']=='route-fresh-start' and '2026-12-04T13:20'<=x['start']<='2026-12-04T14:00'))]
W=[('authoring (10 sm + probe)','12-03T04:39','12-03T04:50'),('party seats','12-03T04:54','12-03T05:12'),('party repair+serial+fan-in','12-03T05:14','12-03T06:08'),('elicitation seats','12-03T06:09','12-03T06:21'),('elicitation repair+fan-in','12-03T06:22','12-03T06:40'),('p1 dispatcher+adversary+repair','12-03T06:48','12-03T07:09'),('re-home','12-04T06:00','12-04T06:10'),('p2 (route-fresh-start label)','12-04T13:20','12-04T14:00'),('strategy author','12-04T14:00','12-04T14:34'),('strategy p1 review','12-04T14:36','12-04T14:44'),('strategy repairs/binding','12-04T14:45','12-04T15:10'),('final AC rows','12-04T20:20','12-04T20:30')]
tot=0;n=0
for nm,a,b in W:
    q=[x for x in r if '2026-'+a<=x['start'][:16]<='2026-'+b]
    print('%-34s n=%3d $%6.1f  wall %s-%s'%(nm,len(q),sum(x['usd'] for x in q),min([x['start'][11:16] for x in q] or ['-']),max([x['end'][11:16] for x in q] or ['-'])))
    tot+=sum(x['usd'] for x in q);n+=len(q)
print(n,len(r),'%.1f'%tot,'%.1f'%sum(x['usd'] for x in r))
