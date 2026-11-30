import json,collections
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
def run(sprint,day,phases,extra_steps=()):
    print('== sprint',sprint)
    rows=[x for x in sp if x['sprint']==sprint and (x['step'] in ('requirements','gate-validation[requirements]','research-requirements')+tuple(extra_steps))]
    if sprint==324:
        rows+=[x for x in sp if x['sprint']==324 and x['start'].startswith('2026-11-23T12:1') or (x['sprint']==324 and x['start'].startswith('2026-11-23T12:2') and x['step'] in('pre-step','unjoined'))]
    seen=set();R=[]
    for x in rows:
        if x['unit'] in seen: continue
        seen.add(x['unit']);R.append(x)
    tot=[0,0.0,0.0]
    for name,lo,hi in phases:
        S=[x for x in R if lo<=x['start'][11:16]<hi]
        roles=collections.Counter(x['role'] for x in S)
        n=len(S);m=sum(x['minutes'] for x in S);u=sum(x['usd'] for x in S)
        tot[0]+=n;tot[1]+=m;tot[2]+=u
        # wall: first start to last end
        print('%-22s n=%3d agent-min=%6.1f usd=%6.1f  %s'%(name,n,m,u,dict(roles)))
    print('sum',tot,'of',len(R))
run(324,'11-23',[('analyst','01:58','02:20'),('authoring','02:20','02:45'),('party seats','02:45','03:01'),('party repair+lanes','03:01','11:00'),('render (party)','11:00','12:12'),('elicitation seats','12:12','12:35'),('elic repair+tail','12:35','13:09'),('adv p1 seats','13:09','13:25'),('adv p1 repair+tail','13:25','13:50'),('adv p2 seats','13:50','14:06'),('p2 repair','14:06','15:00'),('p2 render+chain','15:00','16:00')])
run(323,'11-17',[('analyst+auth','00:00','07:00'),('party','07:00','14:41'),('elicitation','14:41','17:14'),('adv p1','17:14','19:36'),('adv p2+post','19:36','21:00')])
