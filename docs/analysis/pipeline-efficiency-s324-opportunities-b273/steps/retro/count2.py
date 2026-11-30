import sys,json,glob,os,re
sess,t0,t1=sys.argv[1:4]; pats=sys.argv[4:]
f=glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/'+sess+'*.jsonl'))[0]
uses={};res={};nuse=0
for l in open(f):
    ts=''
    try:d=json.loads(l)
    except: continue
    ts=d.get('timestamp','')
    if not (t0<=ts<=t1): continue
    c=(d.get('message') or {}).get('content')
    if not isinstance(c,list): continue
    for x in c:
        if not isinstance(x,dict): continue
        if x.get('type')=='tool_use': uses[x['id']]=(ts,x['name'],json.dumps(x.get('input'),ensure_ascii=False)); nuse+=1
        elif x.get('type')=='tool_result': res[x['tool_use_id']]=bool(x.get('is_error'))
print('tool_use total',nuse,'unique',len(uses))
for p in pats:
    rx=re.compile(p)
    hits=sorted((u[0][11:19],'err' if res.get(i) else ('ok' if i in res else 'nores')) for i,u in uses.items() if rx.search(u[2]))
    print(p,'n',len(hits),'ok',sum(1 for h in hits if h[1]=='ok'),hits[:10])
