import json,glob,os,re,datetime,collections
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
D=os.path.dirname(os.path.abspath(__file__))
def p(x): return datetime.datetime.fromisoformat(x.replace('Z','+00:00')).timestamp()
out=open(D+'/pc_calls.txt','w')
for s in ['fb59fa3a','4eb4a9a3','3616ea71','41f7cec6','e295338f']:
    f=glob.glob(P+s+'*.jsonl')[0]
    calls=[];texts=[];res={}
    for l in open(f,errors='replace'):
        try:r=json.loads(l)
        except:continue
        t=r.get('timestamp');c=(r.get('message') or {}).get('content')
        if not t or not isinstance(c,list): continue
        for b in c:
            if not isinstance(b,dict):continue
            if b.get('type')=='tool_use': calls.append((t,b['name'],json.dumps(b.get('input')),b['id']))
            elif b.get('type')=='tool_result':
                x=b.get('content')
                if isinstance(x,list): x=' '.join(y.get('text','') for y in x if isinstance(y,dict))
                res[b['tool_use_id']]=(t,bool(b.get('is_error')),x or '')
    hit=[i for i,c in enumerate(calls) if re.search(r'push-candidate-ledger|PC-S327',c[2]) and c[1] in('Bash','Edit','Write','mcp__plugin_context-mode_context-mode__ctx_execute')]
    # episodes: hits separated by <=8 minutes
    eps=[]
    for i in hit:
        if eps and p(calls[i][0])-p(calls[eps[-1][-1]][0])<=480: eps[-1].append(i)
        else: eps.append([i])
    for e in eps:
        a,b=e[0],e[-1]
        ids=sorted(set(x[:60] for i in range(a,b+1) for x in re.findall(r'PC-S327-[A-Z0-9-]+',calls[i][2])))
        writes=sum(1 for i in e if re.search(r'>>|"new_string"|write\(|cat <<|\.write',calls[i][2]))
        end=res.get(calls[b][3],(calls[b][0],))[0]
        out.write(f'== {s} {calls[a][0][5:19]} {end[5:19]} min={(p(end)-p(calls[a][0]))/60:.1f} hitcalls={len(e)} allcalls={b-a+1} writes={writes} ids={ids}\n')
    print(s,len(calls),'hits',len(hit),'episodes',len(eps))
