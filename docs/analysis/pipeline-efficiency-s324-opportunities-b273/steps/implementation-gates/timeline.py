"""Per-story gate timeline from seats2.tsv (seats.py + storyfix.py output), sprints 321-324.
Waves: g1 and g2 seats of a story, sorted by start; a new wave starts when a seat starts more than 10 min after the running wave end.
Per story: build end (last build seat end), pre-reviewer start, first wave g1/g2 start-end, g3 first seat start/end, final wave end.
Lead coverage: union of lead unit [first,last] windows from units.jsonl; time outside it is a handoff gap and is subtracted (J_cov).
Prints: per sprint waves per story, overlap g1/g2 in first wave, interval distributions."""
import json, collections, datetime as dt, statistics as st, sys
HERE='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-impl-gates.Mkf44a/'
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
T=lambda s: dt.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
# lead coverage
cov=[]
for l in open(O+'units.jsonl'):
    u=json.loads(l)
    if u['kind']=='lead': cov.append((T(u['first']),T(u['last'])))
cov.sort(); m=[]
for s,e in cov:
    if m and s<=m[-1][1]: m[-1][1]=max(m[-1][1],e)
    else: m.append([s,e])
def covered(a,b):
    if b<=a: return 0.0
    t=0.0
    for s,e in m:
        lo=max(a,s); hi=min(b,e)
        if hi>lo: t+=hi-lo
    return t
print('control: coverage windows',len(m),'uncovered test 2020-01-01..+1h:',covered(T('2020-01-01T00:00:00Z'),T('2020-01-01T01:00:00Z')),'(must be 0); covered over one real lead session >0:',covered(cov[0][0],cov[0][1])>0)
seats=[l.rstrip('\n').split('\t') for l in open(HERE+'seats2.tsv')]
S=collections.defaultdict(list)
for p in seats:
    sp=int(p[0])
    if p[1]=='?' or p[2]=='None': continue
    if sp==324 and p[4]>='2026-11-29T03:40': continue
    g_=('close' if 'closing writer' in p[11].lower() else p[2])
    S[(sp,p[1])].append(dict(g=g_,role=p[3],s=T(p[4]),e=T(p[5]),usd1=float(p[8]),usd5=float(p[9]),desc=p[11]))
PL=collections.defaultdict(list)
for l in open(HERE+'old/plans.tsv'):
    q_=l.rstrip('\n').split('\t')
    if q_[2]=='1': PL[(int(q_[0]),q_[1])].append((int(q_[3]),int(q_[5])))
res=collections.defaultdict(list)
detail={}
for (sp,st_),L in sorted(S.items()):
    gs=sorted([x for x in L if x['g'] in('g1','g2')],key=lambda x:x['s'])
    if not gs: continue
    waves=[];cur=[];ce=0
    for x in gs:
        if cur and x['s']-ce>600: waves.append(cur);cur=[]
        cur.append(x); ce=max(ce,x['e']) if len(cur)>1 else x['e']
    if cur: waves.append(cur)
    build=[x for x in L if x['g']=='build']
    pre=[x for x in L if x['g']=='pre']
    g3=sorted([x for x in L if x['g']=='g3'],key=lambda x:x['s'])
    rew=sorted([x for x in L if x['g']=='rework'],key=lambda x:x['s'])
    w1=waves[0]
    g1=[x for x in w1 if x['g']=='g1']; g2=[x for x in w1 if x['g']=='g2']
    d=dict(waves=len(waves),n1=sum(1 for x in gs if x['g']=='g1'),n2=sum(1 for x in gs if x['g']=='g2'))
    d['build_end']=max((x['e'] for x in build),default=None)
    pl=sorted(PL.get((sp,st_),[]))
    d['handoff']=float(pl[0][1]) if pl else d['build_end']
    d['close_e']=max((x['e'] for x in L if x['g']=='close'),default=None)
    d['pre_s']=min((x['s'] for x in pre),default=None)
    d['g1s']=min((x['s'] for x in g1),default=None); d['g1e']=max((x['e'] for x in g1),default=None)
    d['g2s']=min((x['s'] for x in g2),default=None); d['g2e']=max((x['e'] for x in g2),default=None)
    d['w1s']=min(x['s'] for x in w1); d['w1e']=max(x['e'] for x in w1)
    if d['g1s'] and d['g2s']:
        ov=min(d['g1e'],d['g2e'])-max(d['g1s'],d['g2s'])
        d['overlap_min']=ov/60
    d['wlast_e']=max(x['e'] for x in waves[-1])
    g1all=[x for x in gs if x['g']=='g1']; g2all=[x for x in gs if x['g']=='g2']
    d['fg1s']=min((x['s'] for x in g1all),default=None); d['fg2s']=min((x['s'] for x in g2all),default=None)
    # first g1 wave end / first g2 wave end (seats within 10 min chain of the first seat of that gate)
    def chain_end(xs):
        xs=sorted(xs,key=lambda x:x['s']); 
        if not xs: return None
        e=xs[0]['e']
        for x in xs[1:]:
            if x['s']-e>600: break
            e=max(e,x['e'])
        return e
    d['fg1e']=chain_end(g1all); d['fg2e']=chain_end(g2all)
    g3s_=min((x['s'] for x in L if x['g']=='g3'),default=None)
    pw=[w for w in waves if g3s_ is None or min(x['s'] for x in w)<g3s_]
    d['prefinal_e']=max(x['e'] for x in pw[-1]) if pw else None
    d['g3s']=g3[0]['s'] if g3 else None; d['g3e']=g3[-1]['e'] if g3 else None; d['n3']=len(g3)
    d['rework']=len(rew)
    d['usd1']=sum(x['usd1'] for x in L if x['g'] in('g1','g2','g3','pre'))
    d['usd5']=sum(x['usd5'] for x in L if x['g'] in('g1','g2','g3','pre'))
    d['usd1_rw']=sum(x['usd1'] for x in L if x['g'] in('rework',))
    d['usd5_rw']=sum(x['usd5'] for x in L if x['g'] in('rework',))
    d['wave_sizes']=[(sum(1 for x in w if x['g']=='g1'),sum(1 for x in w if x['g']=='g2')) for w in waves]
    # rework resume: for each rework seat, idle since the latest gate seat end before it
    idle=[]
    for r in rew:
        prev=[x['e'] for x in gs if x['e']<=r['s']+60]
        if prev: idle.append((r['s']-max(prev))/60)
    d['rework_idle']=idle
    # idle intervals
    detail[(sp,st_)]=d
def mins(a,b,cov_=False):
    if a is None or b is None: return None
    raw=(b-a)/60
    if cov_: return covered(a,b)/60
    return raw
rows=collections.defaultdict(lambda: collections.defaultdict(list))
for (sp,st_),d in detail.items():
    # J intervals, raw and lead-covered
    for name,(a,b) in {
      'handoff_to_pre': (d['handoff'],d['pre_s']),
      'handoff_to_firstgate': (d['handoff'],min([v for v in (d['fg1s'],d['fg2s']) if v])),
      'fg1s_to_fg2s': (d['fg1s'],d['fg2s']),
      'fg1e_to_fg2s': (d['fg1e'],d['fg2s']),
      'fg2e_to_fg1e_gap': (d['fg2e'],d['fg1e']),
      'prefinalwave_end_to_g3start': (d['prefinal_e'],d['g3s']),
      'firstpass_end_to_g3start': (max([v for v in (d['fg1e'],d['fg2e']) if v]) if (d['fg1e'] or d['fg2e']) else None,d['g3s']),
      'g3end_to_closeend': (d['g3e'],d['close_e']),
      'handoff_to_g1': (d['handoff'],d['g1s']),
      'handoff_to_wave1': (d['handoff'],d['w1s']),
      'g1start_to_g2start': (d['g1s'],d['g2s']),
      'g1end_to_g2start': (d['g1e'],d['g2s']),
      'wave1end_to_g3start': (d['w1e'],d['g3s']),
      'lastwaveend_to_g3start': (d['wlast_e'],d['g3s']),
      'g3_seat': (d['g3s'],d['g3e']),
    }.items():
        if a is None or b is None: continue
        rows[sp][name+'|raw'].append((b-a)/60)
        rows[sp][name+'|cov'].append(covered(min(a,b),max(a,b))/60*(1 if b>=a else -1))
def q(v):
    v=sorted(v)
    if not v: return 'n=0'
    p90=v[min(len(v)-1,int(round(0.9*(len(v)-1))))]
    return f'n={len(v)} med={st.median(v):.1f} p90={p90:.1f} max={max(v):.1f}'
for sp in (321,322,323,324):
    print('\n== sprint',sp,'stories with waves',sum(1 for k in detail if k[0]==sp))
    for name in ('handoff_to_firstgate','fg1s_to_fg2s','fg1e_to_fg2s','prefinalwave_end_to_g3start','firstpass_end_to_g3start','handoff_to_pre','handoff_to_g1','handoff_to_wave1','g1start_to_g2start','g1end_to_g2start','wave1end_to_g3start','lastwaveend_to_g3start','g3_seat','g3end_to_closeend'):
        for kind in ('raw','cov'):
            print(f'{name:24s} {kind}', q(rows[sp][name+"|"+kind]))
import pickle; pickle.dump(detail,open(HERE+'detail.pkl','wb'))
print('\n== s324 per story')
for (sp,st_),d in sorted(detail.items()):
    if sp!=324: continue
    f=lambda x: dt.datetime.fromtimestamp(x,dt.UTC).strftime('%d %H:%M') if x else '-'
    print(st_,'waves',d['waves'],d['wave_sizes'],'handoff',f(d['handoff']),'pre',f(d['pre_s']),'g1',f(d['g1s']),f(d['g1e']),'g2',f(d['g2s']),f(d['g2e']),'ovl',round(d.get('overlap_min',0)),'g3',f(d['g3s']),f(d['g3e']),'n3',d['n3'],'rw',d['rework'],'idle',[round(x) for x in d['rework_idle']],'$1h',round(d['usd1'],1))
