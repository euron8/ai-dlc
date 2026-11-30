"""Lead tool calls in a UTC window, from lead transcripts of sprint 324 (units.jsonl kind lead). Usage: leadwin.py START END [mode]
mode 'list' prints every call (ts, tool, brief); default prints counts by pattern plus Agent dispatches and AskUserQuestion."""
import json,sys,os,re,collections,datetime as dt
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
T='/Users/n8/.claude/projects/-Users-n8-git-graph/'
a,b=sys.argv[1],sys.argv[2]
mode=sys.argv[3] if len(sys.argv)>3 else 'sum'
leads=[json.loads(l) for l in open(O+'units.jsonl')]
leads=[u for u in leads if u['kind']=='lead' and u['sprint']==324 and u['last']>=a and u['first']<=b]
pat=collections.Counter(); ev=[]
def cls(name,inp):
    if name=='Bash':
        c=inp.get('command','')
        for k,r in (('gate-transition','gate-transition.sh'),('gate-run','gate-run.sh'),('merge-review','merge-review-shards'),('git merge/rebase','git (merge|rebase|cherry|worktree)'),('git other','git '),('sprint-status','sprint-status'),('snapshot','snapshot'),('wait-for-deliverable','wait-for-deliverable'),('pytest/suite','pytest|run-suite|record-run|vitest'),('validate','validate-|check-'),('dispatch-story','dispatch-story|story-transition')):
            if re.search(r,c): return 'Bash:'+k
        return 'Bash:other'
    return name
for u in leads:
    f=T+u['unit']+'.jsonl'
    for l in open(f,errors='replace'):
        try: r=json.loads(l)
        except: continue
        ts=r.get('timestamp') or ''
        if not (a<=ts<=b): continue
        c=(r.get('message') or {}).get('content')
        if not isinstance(c,list): continue
        for x in c:
            if x.get('type')=='tool_use':
                inp=x.get('input',{}); k=cls(x['name'],inp)
                pat[k]+=1
                brief=''
                if x['name']=='Agent': brief=(inp.get('subagent_type','')+' | '+inp.get('description',''))[:90]
                elif x['name']=='Bash': brief=inp.get('command','').replace('\n',' ')[:110]
                elif x['name']=='AskUserQuestion': brief=str(inp)[:200]
                elif x['name'] in ('Read','Edit','Write'): brief=inp.get('file_path','')[-70:]
                ev.append((ts,k,brief))
print('calls',sum(pat.values()),dict(pat.most_common(14)))
if mode=='list':
    for e in ev: print(e[0][11:19],e[1],e[2])
else:
    for e in ev:
        if e[1] in ('Agent','AskUserQuestion','Bash:gate-transition','Bash:gate-run'): print(e[0][11:19],e[1],e[2])
