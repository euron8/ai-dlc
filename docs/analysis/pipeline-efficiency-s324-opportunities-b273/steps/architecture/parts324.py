import json,collections
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
r=[x for x in sp if x['sprint']==324 and '2026-11-23T15:58'<=x['start']<='2026-11-23T23:20']
print('all spawns in window',len(r),collections.Counter(x['step'] for x in r))
W=[('P0 analyst','15:58','16:10'),('P1 chain','16:10','16:39'),('P2 readiness+fold','16:39','17:10'),
('P3 party seats','17:10','17:26'),('P4 party repair','17:26','18:10'),('P6 elicitation','18:10','18:34'),
('P7 elic repair','18:34','18:52'),('P9 adv p1','18:52','19:03'),('P10 p1 repair','19:03','19:16'),
('P11 adv p2','19:16','19:27'),('P11b p2 repair','19:27','19:38'),('P11c adv p3','19:38','19:49'),
('P11d cap ask+p3 repair','19:49','20:14'),('P11e adv p4 (verify)','20:14','20:30'),
('G1 gate pass1','20:30','20:56'),('G2 pass2','20:56','21:18'),('G3 pass3','21:18','21:36'),('G4 pass4','21:36','21:59'),('G5 pass5','21:59','22:59'),('G6 pass6','22:59','23:20')]
tot=[0,0,0.0]
for n,a,b in W:
    rs=[x for x in r if '2026-11-23T'+a<=x['start'][:16]<'2026-11-23T'+b]
    c=collections.Counter(x['role'][:5] for x in rs)
    m=sum(x['minutes'] for x in rs); u=sum(x['usd'] for x in rs)
    first=min([x['start'] for x in rs],default='-')[11:16]; last=max([x['end'] for x in rs],default='-')[11:16]
    print(f"{n:26}{len(rs):4} spawns {m:7.1f} agent-min ${u:6.1f}  {first}-{last}  {dict(c)}")
    tot[0]+=len(rs);tot[1]+=m;tot[2]+=u
print(tot)
