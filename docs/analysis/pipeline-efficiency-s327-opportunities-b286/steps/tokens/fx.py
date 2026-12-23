"""fx.py: first-request decomposition (tokens allocated in proportion to component bytes), brief/role-file reads, skills. python3 -I fx.py"""
import collections, statistics, re, json
exec(open('/private/tmp/claude-501/s/993211726063/scratchpad/tokens-subagent.W32KnP/an.py').read().replace("__name__=='__main__'","False"))
def comps(r):
    c=r['comp']; o=collections.Counter()
    sysb=c.get('sys',[])
    o['base system']=sysb[0] if sysb else 0
    o['embedded contract']=sum(sysb[1:])
    o['tool defs']=sum(c.get('tools',{}).values())
    for i,(role,n,head,skl) in enumerate(c.get('tail',[])):
        if skl: o['skills list']+=skl; o['other tail']+=n-skl
        elif 'CLAUDE.md' in head or 'claudeMd' in head or 'Codebase and user instructions' in head: o['CLAUDE.md+rules']+=n
        elif role=='user' and head.startswith('<system-reminder>\nAs you answer') and n>8000: o['CLAUDE.md+rules']+=n
        elif role=='user' and not head.startswith('<system-reminder'): o['spawn prompt']+=n
        else: o['other tail']+=n
    return o
def fixed(r,h=False):
    cs=r['calls']; c=cs[0]; F=c[1]+c[2]+c[3]; o=comps(r); T=sum(o.values()) or 1
    i,ou,cr,cw1=P[fam(c[7])]
    w=cw1 if (h or c[6]) else 1.25*i
    first=(c[1]*i+c[2]*w+c[3]*cr)/F if F else 0
    out={k:(F*v/T)*(first+(len(cs)-1)*cr)/1e6 for k,v in o.items()}
    return out,F,o,T
def main():
    for s in SP:
        x=[r for r in S(s) if r['calls'] and r['comp'].get('sys') and r['comp'].get('tail')]
        tot=collections.Counter(); tot1=collections.Counter(); byrole=collections.defaultdict(collections.Counter); n=collections.Counter(); F_=collections.defaultdict(list); BPT=collections.defaultdict(list); byt=collections.defaultdict(lambda:collections.defaultdict(list))
        cr_hit=0; Ft=0
        for r in x:
            o,F,b,T=fixed(r); o1,_,_,_=fixed(r,True); tot.update(o); tot1.update(o1); byrole[r['role']].update(o); n[r['role']]+=1; F_[r['role']].append(F); BPT[r['role']].append(T/F)
            for k,v in b.items(): byt[r['role']][k].append(v)
            cr_hit+=r['calls'][0][3]; Ft+=F
        D5=sum(r['d5'] for r in S(s))
        print(f'=== s{s} spawns {len(x)}/{len(S(s))} fixed $5m {sum(tot.values()):.1f} (={100*sum(tot.values())/D5:.1f}% of {D5:.0f}) 1h {sum(tot1.values()):.1f} first-call cache-hit share {cr_hit/Ft:.2f}')
        print('  ',{k:(round(v,1),round(tot1[k],1)) for k,v in tot.most_common()})
        if s>=325:
            for ro in sorted(byrole,key=lambda k:-sum(byrole[k].values()))[:11]:
                print(f'  {ro:22s} n{n[ro]:4d} F~{med(F_[ro])/1e3:.1f}K B/tok {med(BPT[ro]):.2f} $', {k[:8]:round(v,1) for k,v in byrole[ro].most_common()}, 'KB',{k[:8]:round(med(v)/1e3,1) for k,v in byt[ro].items()})
def skills():
    for s in SP:
        g=collections.defaultdict(lambda:[0,0,0.0,0,collections.Counter()])
        for r in S(s):
            v=g[r['role']]; v[0]+=1
            if comps(r).get('skills list'):
                v[1]+=1; v[2]+=fixed(r)[0]['skills list']
            u=[t for t in r['tools'] if t[0]=='Skill' and not t[5]]
            if u: v[3]+=1;
            for t in u: v[4][t[1]]+=1
        print(f's{s} total skills $ {sum(v[2] for v in g.values()):.1f}', {k:(v[0],v[1],round(v[2],1),v[3],dict(v[4])) for k,v in sorted(g.items(),key=lambda kv:-kv[1][2]) if v[1] or v[3]})
    g=collections.defaultdict(lambda:[0,0,0.0])
    for r in S(327):
        if comps(r).get('skills list'):
            v=g[(r['role'],r['seat'])]; v[0]+=1; v[2]+=fixed(r)[0]['skills list']+fixed(r)[0].get('x',0)
            v[1]+=any(t[0]=='Skill' and not t[5] for t in r['tools'])
    for k,v in sorted(g.items(),key=lambda kv:-kv[1][2]): print('327 skills',k,'n',v[0],'used',v[1],'$',round(v[2],1))
def reads():
    for s in SP:
        rf=collections.defaultdict(lambda:[0,set(),0.0]); br=[0,0.0,0];
        for r in S(s):
            i,ou,cr,cw1=P[fam(r['model_ran'])]; n=len(r['calls'])
            for t in r['tools']:
                if t[5] is not False: continue
                d=(t[4] or 0)/2.7*(1.25*i+max(0,n-1-t[6])*cr)/1e6
                a=t[1]
                if '.claude/team-roles/' in a and 'appendix' not in a:
                    fn=re.search(r'team-roles/([\w.-]+?)\.md',a)
                    own='own' if fn and fn.group(1)==r['role'] else 'other'
                    v=rf[(r['role'],own)]; v[0]+=t[4] or 0; v[1].add(r['unit']); v[2]+=d
                if a.endswith('.brief') or re.search(r'\.brief\b|brief\.md',a): br[0]+=t[4] or 0; br[1]+=d; br[2]+=1
        print(f's{s} role-file reads $ own {sum(v[2] for k,v in rf.items() if k[1]=="own"):.1f} other {sum(v[2] for k,v in rf.items() if k[1]=="other"):.1f}',{k:(len(v[1]),round(v[0]/1e3),round(v[2],2)) for k,v in sorted(rf.items(),key=lambda kv:-kv[1][2])[:8]})
        print(f'   brief-file reads {br[2]} KB {br[0]/1e3:.0f} $ {br[1]:.1f}')
    c=collections.Counter()
    for r in S(327):
        if re.search(r'read your (?:full )?role contract',r['brief'],re.I): c[(r['role'],r['seat'],'brief says read')]+=1
    print(c)
main(); skills(); reads()
