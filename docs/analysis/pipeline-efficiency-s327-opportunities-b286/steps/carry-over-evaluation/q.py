import json,glob,os,datetime as dt
B=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
f=glob.glob(B+'fb59fa3a*.jsonl')[0]
ids={}
def T(x): return dt.datetime.fromisoformat(x.replace('Z','+00:00'))
for l in open(f):
    r=json.loads(l);m=r.get('message') or {};c=m.get('content')
    if not isinstance(c,list): continue
    for x in c:
        if x.get('type')=='tool_use' and x['name']=='AskUserQuestion': ids[x['id']]=(r['timestamp'],x['input'])
        if x.get('type')=='tool_result' and x['tool_use_id'] in ids:
            t0,i=ids[x['tool_use_id']];a=r.get('toolUseResult')
            if x.get('is_error'): print(t0[11:19],'DENIED');continue
            print(t0[11:19],'->',r['timestamp'][11:19],round((T(r['timestamp'])-T(t0)).total_seconds()/60,1),'min')
            ans=(a or {}).get('answers',{}) if isinstance(a,dict) else {}
            for q in i['questions']:
                opts=[o['label'] for o in q['options']]
                v=ans.get(q['question'],'?')
                print('   ',q['header'],'| multi',q.get('multiSelect'),'| opts',opts,'| ANSWER:',v[:400])
P=[json.loads(l) for l in open('/private/tmp/claude-501/s/993211726063/scratchpad/out/spawns.jsonl')]
P=[p for p in P if p['sprint'] in(327,'s327') and '2026-12-13T07'<p['start']<'2026-12-13T13:20']
P.sort(key=lambda p:p['start'])
print(len(P),round(sum(p['usd'] for p in P),2))
# waves: group by start minute
w={}
for p in P:
    k=(p['start'][11:15],p['role'],p['step'][:14]);x=w.setdefault(k,[0,0,p['start'],p['end']]);x[0]+=1;x[1]+=p['usd'];x[3]=max(x[3],p['end'])
for k,v in w.items(): print(v[2][11:19],v[3][11:19],k[1],v[0],round(v[1],1),k[2])
