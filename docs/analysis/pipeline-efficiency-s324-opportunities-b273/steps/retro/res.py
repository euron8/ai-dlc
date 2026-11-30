import sys,json,glob,os
sess=sys.argv[1]; t0=sys.argv[2]; t1=sys.argv[3]; maxc=int(sys.argv[4]) if len(sys.argv)>4 else 1500
f=glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/'+sess+'*.jsonl'))[0]
uses={};out=[]
for l in open(f):
    try:d=json.loads(l)
    except: continue
    ts=d.get('timestamp','')
    c=(d.get('message') or {}).get('content')
    if not isinstance(c,list): continue
    for x in c:
        if not isinstance(x,dict): continue
        if x.get('type')=='tool_use' and t0<=ts[11:19]<=t1:
            uses[x['id']]=(ts[11:19],x['name'],json.dumps(x.get('input'))[:int(sys.argv[5]) if len(sys.argv)>5 else 600])
        elif x.get('type')=='tool_result' and x.get('tool_use_id') in uses:
            r=x.get('content')
            if isinstance(r,list): r=' '.join(y.get('text','') for y in r if isinstance(y,dict))
            u=uses[x['tool_use_id']]
            print('##',u[0],u[1],u[2]); print('->',str(r)[:maxc]); print()
