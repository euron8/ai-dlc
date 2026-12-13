import json,re,collections,datetime as dt,statistics as st,sys
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
T=lambda s: dt.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
G={'code-reviewer':'g1','code-reviewer-escalated':'g1','qa':'g2','gate-adjudicator':'g3','pre-reviewer':'pre','dev':'dev','dev-escalated':'dev'}
rows=[json.loads(l) for l in open(O+'spawns.jsonl')]
def story(d):
    d=re.sub(r'[sS]3\d\d[-.]','',d)
    m=re.search(r'(?<![\d.-])(\d)[.-](\d+)(?!\d)',d)
    return f'{m.group(1)}-{m.group(2)}' if m else None
for sp in (325,326):
    by=collections.defaultdict(list); unk=0
    for r in rows:
        if r['sprint']!=sp or r['step'] not in ('implementation','gate-validation[implementation]') or r['role'] not in G: continue
        s=story(r['description'] or '')
        if not s: unk+=1; continue
        by[s].append((T(r['start']),T(r['end']),G[r['role']],r['description'],r['usd'] or 0))
    print('== s',sp,'stories',len(by),'unparsed',unk)
    res=[]
    for s in sorted(by,key=lambda x:tuple(map(int,x.split('-')))):
        L=sorted(by[s]); 
        rev=[x for x in L if x[2] in('g1','g2')]; g3=[x for x in L if x[2]=='g3']; dev=[x for x in L if x[2]=='dev']
        if not rev: print(s,'no review seats'); continue
        f=rev[0][0]
        # build end = last dev seat end that started before first review seat
        pre=[x for x in dev if x[0]<f]
        be=max([x[1] for x in pre]) if pre else None
        # first wave of each gate: chain within 10min
        def wave(gx):
            seats=[x for x in rev if x[2]==gx]
            if not seats: return None
            end=seats[0][1]; last=seats[0][0]
            for x in seats[1:]:
                if x[0]-last<=600: end=max(end,x[1]); last=x[0]
                else: break
            return end
        w1,w2=wave('g1'),wave('g2')
        fpe=max(w for w in (w1,w2) if w)
        g3s=g3[0][0] if g3 else None; g3e=g3[-1][1] if g3 else None
        # last non-g3 review end before g3 first start
        lr=max(x[1] for x in rev if (g3s is None or x[0]<g3s)) if rev else None
        m=lambda a,b:(round((b-a)/60,1) if a and b else None)
        res.append((s,m(be,f),m(f,fpe),m(fpe,g3s),m(lr,g3s),m(g3s,g3e),m(be,g3e),m(f,g3e),len([x for x in rev if x[2]=='g1']),len([x for x in rev if x[2]=='g2']),len(g3),round(sum(x[4] for x in L if x[2]!='dev'),1),dt.datetime.utcfromtimestamp(be).strftime('%m-%d %H:%M') if be else None))
    print('story build_end->firstrev | firstrev->firstpass_end | fpe->g3start | lastrev->g3start | g3span | build_end->g3end | firstrev->g3end | g1seats g2seats g3seats gate$ build_end')
    for r in res: print(*r)
    for i,n in ((5,'g3span'),(3,'fpe->g3start'),(4,'lastrev->g3start'),(6,'build_end->g3end'),(7,'firstrev->g3end')):
        v=[r[i] for r in res if r[i] is not None]
        print(n,'n',len(v),'median',round(st.median(v),1),'mean',round(st.mean(v),1),'max',max(v),'sum',round(sum(v),0))
