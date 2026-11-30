"""Per-sprint summary for s321-s324: gate plans per story (g1,g2,g3, skip), clean-first-time stories, review shards per pass, gate $ per story at 1h and 5m cache-write,
rework seats and idle (lead-covered) before each rework seat. Inputs: old/plans.tsv, old/reviews.tsv, seats2.tsv, units.jsonl (lead coverage)."""
import collections, json, datetime as dt, statistics as st, re
HERE='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-impl-gates.Mkf44a/'
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
T=lambda s: dt.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
cov=sorted((T(u['first']),T(u['last'])) for u in map(json.loads,open(O+'units.jsonl')) if u['kind']=='lead')
m=[]
for s,e in cov:
    if m and s<=m[-1][1]: m[-1][1]=max(m[-1][1],e)
    else: m.append([s,e])
def covered(a,b):
    t=0.0
    for s,e in m:
        lo=max(a,s);hi=min(b,e)
        if hi>lo:t+=hi-lo
    return t
plans=collections.defaultdict(lambda:collections.Counter())
for l in open(HERE+'old/plans.tsv'):
    p=l.rstrip('\n').split('\t'); plans[(int(p[0]),p[1])][p[2]]+=1
rev=collections.defaultdict(list)
for l in open(HERE+'old/reviews.tsv'):
    p=l.rstrip('\n').split('\t'); rev[(int(p[0]),p[1])].append((p[2],int(p[3]),p[5]))
for sp in (321,322,323,324):
    ks=[k for k in plans if k[0]==sp]
    n=len(ks)
    g1=sum(plans[k]['1'] for k in ks); g2=sum(plans[k]['2'] for k in ks); g3=sum(plans[k]['3'] for k in ks); sk=sum(plans[k]['skip'] for k in ks); cl=sum(plans[k]['close'] for k in ks)
    clean=[k[1] for k in ks if plans[k]['1']==1 and plans[k]['2']==1 and plans[k]['3']<=1]
    print(f's{sp}: stories with plans {n}; plans g1 {g1} ({g1/n:.2f}/story) g2 {g2} ({g2/n:.2f}) g3 {g3} ({g3/n:.2f}) skip {sk} close {cl}; stories with exactly one g1 and one g2 plan and <=1 g3: {len(clean)}')
    # first-time clean: p1 verdicts ok and no p2
    ok=0;tot=0
    for k in ks:
        r=rev.get(k,[])
        cr=[x for x in r if x[0]=='code-review']; qa=[x for x in r if x[0]=='qa-validation']
        if not cr or not qa: continue
        tot+=1
        c1=[x for x in cr if x[1]==1]; q1=[x for x in qa if x[1]==1]
        if c1 and q1 and c1[0][2]=='APPROVED' and q1[0][2]=='PASS' and len(cr)==1 and len(qa)==1: ok+=1
    print(f'    review-file view: stories with both review kinds {tot}; p1 APPROVED and PASS and no later review file of either kind: {ok}')
seats=[l.rstrip('\n').split('\t') for l in open(HERE+'seats2.tsv')]
print()
for sp in (321,322,323,324):
    S=[p for p in seats if int(p[0])==sp and not (sp==324 and p[4]>='2026-11-29T03:40')]
    stories=len([k for k in plans if k[0]==sp])
    def tot(f,col): return sum(float(p[col]) for p in S if f(p))
    isclose=lambda p:'closing writer' in p[11].lower()
    gset=lambda p:p[2] in('g1','g2','g3','pre') and not isclose(p)
    n_close=sum(1 for p in S if isclose(p))
    d1=tot(gset,8); d5=tot(gset,9); c1=tot(isclose,8); c5=tot(isclose,9)
    rw=[p for p in S if p[2]=='rework']; rm=[p for p in S if p[2]=='remed']
    print(f's{sp}: stories {stories}; seats g1 {sum(1 for p in S if p[2]=="g1" and not isclose(p))} g2 {sum(1 for p in S if p[2]=="g2")} g3 {sum(1 for p in S if p[2]=="g3")} pre {sum(1 for p in S if p[2]=="pre")} closing-writer {n_close}; gate $ (g1+g2+g3+pre) 1h {d1:.1f} 5m {d5:.1f} -> per story {d1/stories:.2f} / {d5/stories:.2f}; closing writers 1h {c1:.1f} 5m {c5:.1f}; rework dev seats {len(rw)} $1h {sum(float(p[8]) for p in rw):.1f} $5m {sum(float(p[9]) for p in rw):.1f}; remediator seats {len(rm)} $1h {sum(float(p[8]) for p in rm):.1f}')
# shards per pass: seats of a story/gate per wave
for sp in (321,322,323,324):
    S=[p for p in seats if int(p[0])==sp and p[1]!='?' and p[2] in('g1','g2') and 'closing writer' not in p[11].lower() and not (sp==324 and p[4]>='2026-11-29T03:40')]
    by=collections.defaultdict(list)
    for p in S: by[(p[1],p[2])].append((T(p[4]),T(p[5])))
    sizes=collections.defaultdict(list)
    for (st_,g),L in by.items():
        L.sort(); cur=[];ce=0
        for s,e in L:
            if cur and s-ce>600: sizes[g].append(len(cur));cur=[]
            cur.append(s); ce=max(ce,e) if len(cur)>1 else e
        if cur: sizes[g].append(len(cur))
    print(f's{sp} seats per gate wave: g1 waves {len(sizes["g1"])} seats {sum(sizes["g1"])} mean {sum(sizes["g1"])/max(1,len(sizes["g1"])):.2f}; g2 waves {len(sizes["g2"])} seats {sum(sizes["g2"])} mean {sum(sizes["g2"])/max(1,len(sizes["g2"])):.2f}; waves of 1 seat: g1 {sum(1 for x in sizes["g1"] if x==1)} g2 {sum(1 for x in sizes["g2"] if x==1)}')
# rework idle (covered)
print()
for sp in (321,322,323,324):
    S=[p for p in seats if int(p[0])==sp and p[1]!='?' and not (sp==324 and p[4]>='2026-11-29T03:40')]
    by=collections.defaultdict(list)
    for p in S: by[p[1]].append(p)
    raw=[];cv=[]
    for st_,L in by.items():
        gates=[T(p[5]) for p in L if p[2] in('g1','g2','g3') and 'closing writer' not in p[11].lower()]
        for p in L:
            if p[2]!='rework': continue
            prev=[e for e in gates if e<=T(p[4])+120]
            if not prev: continue
            a=max(prev); b=T(p[4])
            raw.append((b-a)/60); cv.append(covered(a,b)/60)
    def q(v):
        v=sorted(v)
        return 'n=0' if not v else f'n={len(v)} med={st.median(v):.1f} p90={v[int(0.9*(len(v)-1))]:.1f} max={max(v):.1f} sum={sum(v):.0f}'
    print(f's{sp} rework seat start minus previous gate-seat end: raw {q(raw)} | lead-session-covered {q(cv)}')
