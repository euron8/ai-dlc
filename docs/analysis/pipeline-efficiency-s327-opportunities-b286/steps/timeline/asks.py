"""Every AskUserQuestion in s327 lead sessions: asked, answered, wait h, option labels, last subagent record inside the wait."""
import json,glob,os,datetime as dt
D=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
def ts(s): return dt.datetime.fromisoformat(s.replace('Z','+00:00'))
tot=0;n=0;allw=[]
for f in sorted(glob.glob(D+'*.jsonl')):
    asks={}; res={}
    for l in open(f):
        try: r=json.loads(l)
        except: continue
        t=r.get('timestamp','')
        if not ('2026-12-12T19:47'<=t<'2026-12-23T06:00'): continue
        c=(r.get('message') or {}).get('content')
        if not isinstance(c,list): continue
        for b in c:
            if not isinstance(b,dict): continue
            if b.get('type')=='tool_use' and b.get('name')=='AskUserQuestion': asks[b['id']]=(t,b['input'])
            if b.get('type')=='tool_result' and b.get('tool_use_id') in asks: res[b['tool_use_id']]=(t,bool(b.get('is_error')))
    if not asks: continue
    sid=os.path.basename(f)[:-6]
    subs=[]
    for g in glob.glob(D+sid+'/subagents/**/*.jsonl',recursive=True):
        for l in open(g):
            i=l.find('"timestamp":"')
            if i>=0: subs.append(l[i+13:i+37])
    subs.sort()
    for i,(t,inp) in sorted(asks.items(),key=lambda x:x[1][0]):
        if i not in res: allw.append((t,None,None,sid[:8],inp,None,0,False)); continue
        a,err=res[i]; w=(ts(a)-ts(t)).total_seconds()/3600
        inside=[s for s in subs if t<s<a]
        allw.append((t,a,w,sid[:8],inp,inside[-1] if inside else None,len(inside),err))
allw.sort()
print('asks',len(allw),'answered',sum(1 for x in allw if x[1]),'denied',sum(x[7] for x in allw),'wait>0.5h',sum(1 for x in allw if x[2] and x[2]>0.5),'sum>0.5h %.1f'%sum(x[2] for x in allw if x[2] and x[2]>0.5),'sum all %.1f'%sum(x[2] or 0 for x in allw))
for t,a,w,s,inp,last,n,err in allw:
    if w is not None and w<0.5: continue
    q=inp.get('questions',[])
    print('\n%s -> %s %.2fh %s nQ=%d err=%s subRecsInWait=%d lastSub=%s'%(t[5:16],a and a[5:16],w or -1,s,len(q),err,n,last and last[5:16]))
    for x in q:
        print('  Q:',x.get('question','')[:260].replace('\n',' '))
        print('  opts:',[o.get('label','')[:50] for o in x.get('options',[])])
