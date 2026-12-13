import json,re,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
P={'opus':(4,20,0.2,8),'sonnet':(2,10,0.2,4),'haiku':(.1,.5,.01,.2),'fable':(10,50,.25,20)}
units={}
for l in open(O+'units.jsonl'):
    u=json.loads(l)
    if u['kind']=='sub' and u['sprint'] in (324,325,326): units[u['unit']]=u
def usd(u,rate):
    t=0.0
    for k,v in u['tok'].items():
        model=k.split('|')[1]; fam=[f for f in P if f in model]
        if not fam: continue
        i,o,cr,cw=P[fam[0]]
        if rate=='5m': cw=1.25*i
        t+=(v[0]*i+v[3]*o+v[2]*cr+v[1]*cw)/1e6
    return t
G={'code-reviewer':'g1','code-reviewer-escalated':'g1','qa':'g2','gate-adjudicator':'g3','pre-reviewer':'pre'}
A=collections.defaultdict(lambda:[0,0.0,0.0,0.0])
for l in open(O+'spawns.jsonl'):
    r=json.loads(l)
    if r['sprint'] in (324,325,326) and r['step'] in('implementation','gate-validation[implementation]') and r['role'] in G:
        if r['sprint']==324 and r['start']>'2026-11-29T03:40': continue
        u=units.get(r['unit'])
        if not u: continue
        a=A[(r['sprint'],G[r['role']])]; a[0]+=1;a[1]+=r['usd'] or 0;a[2]+=usd(u,'1h');a[3]+=usd(u,'5m')
for s in (324,325,326):
    t=[sum(A[(s,g)][i] for g in('g1','g2','g3','pre')) for i in range(4)]
    print(s,{g:(A[(s,g)][0],round(A[(s,g)][1],1)) for g in('g1','g2','g3','pre')},'TOTAL seats',t[0],'spawns.usd',round(t[1],1),'recomp1h',round(t[2],1),'5m',round(t[3],1))
