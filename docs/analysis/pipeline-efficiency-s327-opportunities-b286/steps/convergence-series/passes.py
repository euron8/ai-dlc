import json,glob,os,datetime as dt
B='/private/tmp/claude-501/s/993211726063/scratchpad/'
T=lambda s:dt.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
S=[json.loads(l) for l in open(B+'out/spawns.jsonl')]
S=[s for s in S if s['sprint']==327 and s['role']!='gate-adjudicator']
P={"opus":(4,8,.20,20),"sonnet":(2,4,.10,10),"haiku":(.1,.2,.01,.5),"fable":(10,20,.25,50)}
want={s['unit'] for s in S}; d5={}
for l in open(B+'out/units.jsonl'):
    u=json.loads(l)
    if u['unit'] in want:
        x=0
        for k,d in u['tok'].items():
            for f,p in P.items():
                if f in k.split('|',1)[1]: x+=d[1]*(p[1]-1.25*p[0])/1e6
        d5[u['unit']]=x
# lead record times, ask waits
lead=[];ask=[]
R=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
for f in glob.glob(R+'/*.jsonl'):
    if os.path.getmtime(f)<dt.datetime(2026,12,13).timestamp(): continue
    ts=[];use={}
    for l in open(f,errors='replace'):
        try:r=json.loads(l)
        except: continue
        t=r.get('timestamp')
        if not t or not ('2026-12-13T07'<t<'2026-12-23T06'): continue
        ts.append(T(t))
        c=(r.get('message') or {}).get('content')
        if isinstance(c,list):
            for x in c:
                if x.get('type')=='tool_use' and x.get('name')=='AskUserQuestion': use[x['id']]=T(t)
                if x.get('type')=='tool_result' and x.get('tool_use_id') in use: ask.append((use.pop(x['tool_use_id']),T(t)))
    ts.sort()
    for a,b in zip(ts,ts[1:]):
        if b-a<=600: lead.append((a,b))
def union(iv):
    out=[]
    for a,b in sorted(iv):
        if out and a<=out[-1][1]: out[-1][1]=max(out[-1][1],b)
        else: out.append([a,b])
    return out
def clip(iv,a,b): return [(max(x,a),min(y,b)) for x,y in iv if min(y,b)>max(x,a)]
def sub(iv,cut):
    out=[]
    for a,b in union(iv):
        for x,y in union(cut):
            if y<=a or x>=b: continue
            if x>a: out.append((a,x))
            a=max(a,y)
        if b>a: out.append((a,b))
    return out
ln=lambda iv:sum(b-a for a,b in union(iv))/60
spawniv=[(T(s['start']),T(s['end'])) for s in S if not s['role'].endswith('dispatcher')]
W="""CE p1 13T11:16 13T11:39
CE p2 13T11:39 13T12:10
REQ p1 13T18:00 13T20:30
REQ p2 13T20:30 13T21:20
REQ p3 13T21:20 13T22:02
REQ p4(+CUT) 13T22:02 14T23:10
REQ p5(+CUT) 14T23:10 15T13:15
REQ p6(+CUT) 15T13:15 15T14:25
REQ p7 15T14:25 15T15:10
ARCH p1 15T17:40 15T19:00
ARCH p2 15T19:00 15T19:38
ARCH p3 15T19:38 15T20:05
ST p1 15T23:40 16T00:15
ST p2(dead) 16T00:15 16T00:52
ST p3 17T02:15 18T19:50
ST p4 18T19:50 20T23:00
ST p5 20T23:00 22T11:10
ST p6 22T11:10 22T14:43
ST p7 22T14:43 22T15:20"""
print('pass | adv n/min-wall/$1h/$5m | repair n/wall/$1h/$5m | other n/$ | in-session min | of which no-agent min | ask wait min')
for line in W.splitlines():
    *name,a,b=line.split(); a,b=T('2026-12-'+a+':00Z'),T('2026-12-'+b+':00Z')
    xs=[s for s in S if a<=T(s['start'])<b]
    def g(pred):
        y=[s for s in xs if pred(s)]
        if not y: return '0'
        u=sum(s['usd'] for s in y)
        return f"{len(y)}/{ln([(T(s['start']),T(s['end'])) for s in y]):.0f}m/${u:.1f}/${u-sum(d5.get(s['unit'],0) for s in y):.1f}"
    act=sub(clip(union(lead+spawniv),a,b),ask)
    noag=sub(act,spawniv)
    print(' '.join(name),'|',g(lambda s:s['role']=='adversary'),'|',g(lambda s:s['role'] in('remediator','protected-path-editor')),'|',g(lambda s:s['role'] not in('adversary','remediator','protected-path-editor')),'|',f"{ln(act):.0f} | {ln(noag):.0f} | {ln(clip(ask,a,b)):.0f}")
