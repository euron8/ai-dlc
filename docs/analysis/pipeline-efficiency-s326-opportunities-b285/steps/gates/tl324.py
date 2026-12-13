import json,re,collections,datetime as dt,statistics as st
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
T=lambda s: dt.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
G={'code-reviewer':'g1','code-reviewer-escalated':'g1','qa':'g2','gate-adjudicator':'g3','pre-reviewer':'pre','dev':'dev','dev-escalated':'dev'}
rows=[json.loads(l) for l in open(O+'spawns.jsonl')]
def story(d):
    d=re.sub(r'[sS]3\d\d[-.]','',d)
    m=re.search(r'(?<![\d.-])(\d)[.-](\d+)(?!\d)',d)
    return f'{m.group(1)}-{m.group(2)}' if m else None
iso=lambda t: dt.datetime.fromtimestamp(t,dt.timezone.utc).strftime('%m-%d %H:%M')
m=lambda a,b:(round((b-a)/60) if a and b else None)
out={}
for sp in (324,):
    by=collections.defaultdict(list)
    for r in rows:
        if r['sprint']!=sp or r['step'] not in ('implementation','gate-validation[implementation]') or r['role'] not in G: continue
        s=story(r['description'] or '')
        if not s: continue
        cw='closing writer' in (r['description'] or '').lower()
        g='close' if cw else G[r['role']]
        by[s].append((T(r['start']),T(r['end']),g,r['usd'] or 0,r['description']))
    print('== s',sp)
    print('story handoff(first pre/rev) | handoff->g3end | firstrev->firstpass_end | lastrev->g3first | g3 span | g3end->close | seats g1/g2/g3 | gate$')
    R=[]
    for s in sorted(by,key=lambda x:tuple(map(int,x.split('-')))):
        L=sorted(by[s]); H=[x for x in L if x[2] in('pre','g1','g2')]
        rev=[x for x in L if x[2] in('g1','g2')]; g3=[x for x in L if x[2]=='g3']; cl=[x for x in L if x[2]=='close']
        if not rev or not g3 or not H: continue
        h=H[0][0]; fr=rev[0][0]
        lr_before=[x[1] for x in rev if x[0]<g3[0][0]] if g3 else []
        lr=max(lr_before) if lr_before else None
        # first pass end: the first-wave: all rev seats within 10 min chain of first rev start
        fe=rev[0][1]; last=rev[0][0]
        for x in rev[1:]:
            if x[0]-last<=600: fe=max(fe,x[1]); last=x[0]
        row=(s,iso(h),m(h,g3[-1][1]),m(fr,fe),m(lr,g3[0][0]),m(g3[0][0],g3[-1][1]),m(g3[-1][1],cl[-1][1]) if cl else None,
          f"{len([x for x in rev if x[2]=='g1'])}/{len([x for x in rev if x[2]=='g2'])}/{len(g3)}",round(sum(x[3] for x in L if x[2] in('pre','g1','g2','g3','close')),1))
        R.append(row); print(*row)
    for i,n in ((2,'handoff->g3end'),(4,'lastrev->g3first'),(5,'g3span'),(6,'g3end->close')):
        v=[r[i] for r in R if r[i] is not None]
        print(n,'n',len(v),'median',round(st.median(v)),'mean',round(st.mean(v)),'max',max(v),'sum',sum(v))
    print('gate$ total',round(sum(r[8] for r in R),1))
