import sys,json,glob,os,re
sess,t0,t1=sys.argv[1:4]; pats=sys.argv[4:]
f=glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/'+sess+'*.jsonl'))[0]
uses={};res={}
for l in open(f):
    try:d=json.loads(l)
    except: continue
    ts=d.get('timestamp','')
    c=(d.get('message') or {}).get('content')
    if not isinstance(c,list): continue
    for x in c:
        if not isinstance(x,dict): continue
        if x.get('type')=='tool_use': uses[x['id']]=(ts,x['name'],json.dumps(x.get('input')))
        elif x.get('type')=='tool_result': res[x['tool_use_id']]=bool(x.get('is_error'))
for p in pats:
    rx=re.compile(p)
    hits=[(u[0][11:19],res.get(i)) for i,u in uses.items() if t0<=u[0][:19]<=t1 and u[1] in('Bash','mcp__plugin_context-mode_context-mode__ctx_execute') and rx.search(u[2])]
    hits.sort()
    print(p,'n',len(hits),'executed',sum(1 for h in hits if h[1] is False),hits[:12])
