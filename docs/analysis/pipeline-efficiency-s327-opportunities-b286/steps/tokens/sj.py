"""sj.py: subject-document tool results (Read/Bash/ctx), advisor, output side, expiry, tool use. python3 -I sj.py"""
import collections, re, json, datetime
exec(open('/private/tmp/claude-501/s/993211726063/scratchpad/tokens-subagent.W32KnP/an.py').read().replace("__name__=='__main__'","False"))
CL=[('stories',r'planning-artifacts/s3\d\d/stories/|stories/story-|/story-\d'),('SPEC',r'SPEC\.md'),('PRD',r'prd\.md|prd-history'),('architecture',r'docs/architecture\.md'),('carry-over eval/backlog',r'carry-over-(evaluation|backlog)\.md'),('architecture-context',r'architecture-context\.md'),('escalations pending',r'escalations/pending\.md'),('brief/focus',r'\.brief|focus\.txt'),('role file',r'team-roles/'),('engine step/skill',r'\.claude/skills'),('shards/findings',r'/shards/|party-mode/'),('code',r'\.(py|sh|ts|js)\b')]
def cls(a):
    for n,p in CL:
        if re.search(p,a): return n
    return 'other'
SUBJ=('stories','SPEC','PRD','architecture','carry-over eval/backlog','architecture-context')
def carried(r,t):
    i,o,cr,cw1=P[fam(r['model_ran'])]; n=len(r['calls']); tok=(t[4] or 0)/2.7
    return tok*1.25*i/1e6, tok*max(0,n-1-t[6])*cr/1e6
def subject():
    for s in (325,327):
        g=collections.defaultdict(lambda:[0,0,0.0,0.0,set()])
        for r in S(s):
            for t in r['tools']:
                if t[0] not in ('Read','Bash','mcp__plugin_context-mode_context-mode__ctx_execute') or t[5] is not False: continue
                k=cls(t[1]); w,c=carried(r,t); v=g[k]; v[0]+=1; v[1]+=t[4]; v[2]+=w; v[3]+=c; v[4].add(r['unit'])
        D5=sum(r['d5'] for r in S(s))
        print(f'--- s{s} tool results carried ($5m write, $read), total sub $5m {D5:.0f}')
        for k,v in sorted(g.items(),key=lambda kv:-(kv[1][2]+kv[1][3])): print(f'  {k:26s} calls {v[0]:5d} KB {v[1]/1e3:7.0f} spawns {len(v[4]):4d} write {v[2]:6.1f} read {v[3]:6.1f}')
    # per seat per pass: subject bytes
    g=collections.defaultdict(list)
    for r in S(327):
        b=collections.Counter(); w=c=0
        for t in r['tools']:
            if t[0] not in ('Read','Bash','mcp__plugin_context-mode_context-mode__ctx_execute') or t[5] is not False: continue
            k=cls(t[1])
            if k in SUBJ: b[k]+=t[4]; a,bb=carried(r,t); w+=a; c+=bb
        g[(r['seat'],r['step'].split('[')[0])].append((sum(b.values()),b,w,c,r['d5']))
    print('--- s327 subject bytes per spawn by seat x step: n, median KB, total $write, $read, $spawn total; KB by doc')
    for k,v in sorted(g.items(),key=lambda kv:-sum(x[2]+x[3] for x in kv[1]))[:16]:
        bt=collections.Counter()
        for x in v: bt.update(x[1])
        print(k,len(v),round(med([x[0] for x in v])/1e3,1),round(sum(x[2] for x in v),1),round(sum(x[3] for x in v),1),round(sum(x[4] for x in v),1),{a:round(b/1e3/len(v),1) for a,b in bt.most_common(5)})
def advisor():
    for s in SP:
        x=S(s); a=[y for r in x for y in r['advs']]
        print(f's{s} iters {len(a)} $ {sum(map(advc,a)):.1f} cache_read {sum(y[4] for y in a)} cache_write {sum(y[5] for y in a)} in_tok {sum(y[2] for y in a)/1e6:.1f}M out {sum(y[3] for y in a)/1e6:.2f}M med_in {med([y[2] for y in a])/1e3:.0f}K med_out {med([y[3] for y in a])} models {collections.Counter(y[1] for y in a)}')
        print('   in$',round(sum(y[2]*P[fam(y[1])][0] for y in a)/1e6,1),'out$',round(sum(y[3]*P[fam(y[1])][1] for y in a)/1e6,1))
    for key in (lambda r:(r['role'],r['model_ran']), lambda r:r['seat']):
        g=collections.defaultdict(list)
        for r in S(327): g[key(r)].append(r)
        print('--- s327: n, spawns>=1, iters/spawn dist, $, med first-iter in K, last in K')
        for k,v in sorted(g.items(),key=lambda kv:-sum(r['adv'] for r in kv[1]))[:14]:
            w=[r for r in v if r['advs']]
            if not w: print(k,len(v),0); continue
            print(k,len(v),len(w),dict(sorted(collections.Counter(len(r['advs']) for r in v).items())),round(sum(r['adv'] for r in v),1),round(med([r['advs'][0][2] for r in w])/1e3),round(med([r['advs'][-1][2] for r in w])/1e3))
def output():
    g=collections.defaultdict(lambda:[0,0,0,0,0,0])
    for r in S(327):
        v=g[r['seat']]; v[0]+=len(r['calls']); v[1]+=sum(c[4] for c in r['calls']); v[2]+=sum(c[5] for c in r['calls']); v[5]+=1
        v[3]+=sum(t[7] for t in r['tools'] if t[0] in ('Write','Edit') and t[5] is False); v[4]+=sum(c[4]*P[fam(c[7])][1] for c in r['calls'])/1e6
    print('--- s327 output: seat, n, out Mtok, think share, Write/Edit input KB per spawn, $out')
    for k,v in sorted(g.items(),key=lambda kv:-kv[1][4]): print(f'  {k:28s} {v[5]:4d} {v[1]/1e6:5.2f} {v[2]/max(v[1],1):.2f} {v[3]/v[5]/1e3:5.1f} {v[4]:6.1f}')
def expiry():
    def ts(x): return datetime.datetime.fromisoformat(x.replace('Z','+00:00')).timestamp()
    for s in SP:
        n=0;d=0.0;gaps=[];c=collections.Counter();wt=0
        for r in S(s):
            i0=r['calls']
            for i in range(1,len(i0)):
                p=i0[i-1];q=i0[i];g=ts(q[0])-ts(p[0]);ctx=p[1]+p[2]+p[3];inp,o,cr,_=P[fam(q[7])]
                if g>300: wt+=1
                if g>300 and q[2]>0.8*ctx and ctx>20000:
                    n+=1;d+=q[2]*(1.25*inp-cr)/1e6;gaps.append(g/60);c[(r['role'],r['step'].split('[')[0])]+=1
        x=S(s); w5=sum(c_[2]-c_[6] for r in x for c_ in r['calls']);
        prem=sum((c_[2])*(P[fam(c_[7])][3]-1.25*P[fam(c_[7])][0]) for r in x for c_ in r['calls'])/1e6
        print(f's{s} gaps>300s {wt}; full rewrites after gap {n} $ over a read {d:.1f} med gap {med(gaps):.0f} min; 1h premium on all writes {prem:.1f}; {c.most_common(4)}')
def tooluse():
    g=collections.defaultdict(lambda:collections.Counter()); n=collections.Counter()
    for r in S(327):
        n[r['role']]+=1
        for nm in {t[0] for t in r['tools']}: g[r['role']][nm]+=1
    for ro in ('adversary','remediator','architect','tea','pm','dev'):
        have=collections.Counter(); kb={}
        for r in S(327):
            if r['role']==ro:
                for k,v in r['comp']['tools'].items(): have[k]+=1; kb[k]=v
        print(ro,n[ro],'defs:',{k:(kb[k],have[k],g[ro][k]) for k in have})
for a in (sys.argv[1:] or ['subject','advisor','output','expiry','tooluse']): globals()[a]()
