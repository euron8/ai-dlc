import sys,glob,os,json,re
R=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
u,a,b=sys.argv[1:4]
f=glob.glob(R+u+'*.jsonl')[0]
ids={}
for l in open(f):
    try:o=json.loads(l)
    except:continue
    t=o.get('timestamp','')
    if not t or t<a or t>b: continue
    c=(o.get('message') or {}).get('content')
    if not isinstance(c,list):continue
    for x in c:
        if x.get('type')=='tool_use' and x['name']=='AskUserQuestion':
            ids[x['id']]=t
            for q in x['input']['questions']:
                print(t[11:19],'Q[%s]'%q.get('header'),q['question'][:420].replace('\n',' '),'| OPTS:',[o['label'] for o in q['options']])
        if x.get('type')=='tool_result' and x.get('tool_use_id') in ids:
            r=x.get('content'); r=r if isinstance(r,str) else json.dumps(r)
            ans=re.findall(r'"([^"]{0,60})"="([^"]{0,300})"',r) 
            print(t[11:19],'ANS after',ids[x['tool_use_id']][11:19],[ (re.sub(r'.*','',q)[:0],v) for q,v in ans] if ans else r[-400:])
