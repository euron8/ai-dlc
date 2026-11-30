import json,collections,sys
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
P={'opus':(4,20,0.2),'sonnet':(2,10,0.2),'haiku':(.1,.5,.01),'fable':(10,50,.25)}
units={}
for l in open(O+'units.jsonl'):
    u=json.loads(l)
    units[u['unit']]=u
def fam(m):
    for f in P:
        if f in m: return f
    return None
def cost(u):
    c1=c5=ct=0.0
    for k,d in u['tok'].items():
        f=fam(k.split('|',1)[1])
        if not f: continue
        i,o,cr=P[f]
        inn,cw,crd,out,calls,cw5,cw1=d
        base=(inn*i+out*o+crd*cr)/1e6
        c1+=base+cw*2*i/1e6
        c5+=base+cw*1.25*i/1e6
        rest=cw-cw5-cw1
        ct+=base+(cw5*1.25*i+cw1*2*i+rest*2*i)/1e6
    return c1,c5,ct
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
def pop(sprint):
    if sprint==324:
        return [s for s in sp if s['sprint']==324 and '2026-11-29T00:15'<=s['start']<'2026-11-29T13:40']
    return [s for s in sp if s['sprint']==sprint and s['step'] in('sprint-review','gate-validation[sprint-review]')]
for sprint in (321,322,323,324):
    rs=pop(sprint)
    agg=collections.defaultdict(lambda:[0,0.0,0.0,0.0,0.0])
    miss=0
    for s in rs:
        u=units.get(s['unit'])
        if not u: miss+=1; continue
        c1,c5,ct=cost(u)
        r=s['role'].replace('-escalated','')
        a=agg[r]; a[0]+=1;a[1]+=s['minutes'];a[2]+=c1;a[3]+=c5;a[4]+=ct
    print('== s%d spawns %d missing-unit %d'%(sprint,len(rs),miss))
    T=[0,0,0,0,0]
    for r,a in sorted(agg.items()):
        print('  %-14s n=%3d agent-min=%6.0f 1h=$%6.1f 5m=$%6.1f tiered=$%6.1f'%(r,a[0],a[1],a[2],a[3],a[4]))
        for i in range(5): T[i]+=a[i]
    print('  TOTAL n=%d min=%.0f 1h=$%.1f 5m=$%.1f tiered=$%.1f'%tuple(T))
