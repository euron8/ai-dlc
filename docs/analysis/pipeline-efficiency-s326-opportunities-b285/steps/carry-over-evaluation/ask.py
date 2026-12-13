import sys,glob,os,json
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
    if o.get('type')=='user' and isinstance(c,str) and 'task-notification' not in c and 'system-reminder' not in c:
        print(t[11:19],'USER:',c[:int(sys.argv[4]) if len(sys.argv)>4 else 1500]);continue
    if not isinstance(c,list):continue
    for x in c:
        if x.get('type')=='tool_use' and x['name']=='AskUserQuestion':
            ids[x['id']]=t; print(t[11:19],'ASK:',json.dumps(x['input'])[:2500])
        if x.get('type')=='tool_result' and x.get('tool_use_id') in ids:
            r=x.get('content'); print(t[11:19],'ANSWER(wait from',ids[x['tool_use_id']][11:19],'):',(r if isinstance(r,str) else json.dumps(r))[:1200])
