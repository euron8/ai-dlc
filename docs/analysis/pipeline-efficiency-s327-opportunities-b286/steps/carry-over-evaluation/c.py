import json,collections,glob,os,datetime as dt
O='/private/tmp/claude-501/s/993211726063/scratchpad/out/'
P=[json.loads(l) for l in open(O+'spawns.jsonl')]
U={u['unit']:u for u in map(json.loads,open(O+'units.jsonl'))}
def rates(m):
    return (4,5,8) if 'opus' in m else (2,2.5,4) if 'sonnet' in m else None
def cost(sel):
    h=m=0;n=0;miss=0
    for p in sel:
        u=U.get(p['unit'])
        h+=p['usd']
        if not u: miss+=1; m+=p['usd'];continue
        cw=sum(v[1] for v in u['tok'].values());r=rates(p['model_ran'])
        m+=p['usd']-(cw*(r[2]-r[1])/1e6 if r else 0)
    return len(sel),round(h,1),round(m,1),round(sum(p['minutes'] for p in sel)),miss
def co(sp): return [p for p in P if p['sprint'] in(sp,'s%d'%sp) and 'carry-over' in p['step']]
for sp in(324,325,327): print(sp,'spawns,$1h,$5m,agentmin,miss',cost(co(sp)))
s=co(327)
W=[('analyst',lambda p:p['role']=='analyst'),
('party',lambda p:'07:33'<p['start'][11:16]<'07:36'),
('party repair',lambda p:'07:44'<=p['start'][11:16]<'08:20'),
('elicit',lambda p:'10:37'<=p['start'][11:16]<'10:48'),
('elicit repair',lambda p:'10:48'<=p['start'][11:16]<'11:12'),
('p1',lambda p:'11:16'<=p['start'][11:16]<'11:25'),
('p1 repair',lambda p:'11:25'<=p['start'][11:16]<'11:39'),
('p2',lambda p:'11:39'<=p['start'][11:16]<'11:53'),
('p2 repair',lambda p:'11:54'<=p['start'][11:16]<'11:58'),
('gate1 adj',lambda p:p['start'][11:16]=='12:21'),
('gate repair',lambda p:p['start'][11:16]=='12:30'),
('gate2 adj',lambda p:p['start'][11:16]=='12:53'),]
for n,f in W: print(n,cost([p for p in s if f(p)]))
# s325 by role
for sp in(325,327):
    c=collections.defaultdict(list)
    for p in co(sp): c[p['role']].append(p)
    print(sp,{k:cost(v)[:3] for k,v in c.items()})
# lead calls / compactions in window
f=glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/fb59fa3a*.jsonl'))[0]
ids=set();ids2=set();comp=0;tools=0;tmin=collections.Counter()
for l in open(f):
    r=json.loads(l);t=r.get('timestamp','')[11:19];d=r.get('timestamp','')[:10]
    if d!='2026-12-13': continue
    if '07:07:25'<=t<='13:05:12':
        if r.get('type')=='assistant': ids.add(r['message'].get('id'))
        if r.get('subtype')=='compact_boundary': comp+=1
    if '12:02:50'<=t<='13:05:12' and r.get('type')=='assistant': ids2.add(r['message'].get('id'))
print('lead calls step',len(ids),'gate',len(ids2),'compactions',comp)
# requirements after 12-15T11:51 ruling
R=[p for p in P if p['sprint'] in(327,'s327') and p['step'].startswith(('requirements','gate-validation[requirements')) and p['start']>'2026-12-15T11:51']
print('req spawns after FVS re-ruling',cost(R),min((p['start'] for p in R),default=None),max((p['end'] for p in R),default=None))
