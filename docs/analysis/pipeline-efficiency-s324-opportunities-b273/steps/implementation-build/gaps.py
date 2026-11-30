import json,glob,os,sys,collections
from datetime import datetime,timezone
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
def T(s): return datetime.strptime(s[:19],'%Y-%m-%dT%H:%M:%S').replace(tzinfo=timezone.utc).timestamp()
for SP in (323,324):
    units=[]
    for l in open(O+'spawns.jsonl'):
        r=json.loads(l)
        if r['sprint']==SP and r['role'] in('dev','dev-escalated') and r['step'] in('implementation','gate-validation[implementation]'): units.append(r)
    ng=0;idle=0;life=0;act=0;resum=0;withgap=0;tool_ms=0
    big=[]
    for r in units:
        fs=glob.glob(H+'*/subagents/'+r['unit']+'.jsonl')
        if not fs: continue
        ts=[]
        nuser=0
        for l in open(fs[0]):
            try: x=json.loads(l)
            except: continue
            if x.get('timestamp'): ts.append(T(x['timestamp']))
            if x.get('type')=='user':
                c=x['message'].get('content')
                if isinstance(c,str) or (isinstance(c,list) and any(b.get('type')=='text' for b in c)): nuser+=1
        ts.sort()
        life+=(ts[-1]-ts[0])/60
        g=[(b-a) for a,b in zip(ts,ts[1:]) if b-a>300]
        ng+=len(g); idle+=sum(g)/60; act+=((ts[-1]-ts[0])-sum(g))/60
        if g: withgap+=1
        resum+=max(0,nuser-1)
        big.append((r['description'][:35],round((ts[-1]-ts[0])/60),len(g),round(sum(g)/60),nuser-1))
    print('s%d dev seats %d life_min %.0f active_min %.0f idle(gaps>300s) %.0f in %d gaps; seats with gap %d; text-user-msgs after first (resumes, incl. notifications) %d'%(SP,len(units),life,act,idle,ng,withgap,resum))
    for b in sorted(big,key=lambda b:-b[3])[:6]: print('   ',b)
