import sys,json,glob,os,re
sess,t0,t1,pat,n=sys.argv[1],sys.argv[2],sys.argv[3],sys.argv[4],int(sys.argv[5]) if len(sys.argv)>5 else 500
f=glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')+sess+'*.jsonl')[0]
uses={};
for l in open(f):
    try:d=json.loads(l)
    except:continue
    ts=d.get('timestamp','')
    c=(d.get('message') or {}).get('content')
    if not isinstance(c,list):continue
    for x in c:
        if not isinstance(x,dict):continue
        if x.get('type')=='tool_use':
            inp=x['input'];s=json.dumps(inp)[:1500]
            uses[x['id']]=(ts,x['name'],s)
        elif x.get('type')=='tool_result' and x['tool_use_id'] in uses:
            u=uses[x['tool_use_id']]
            if t0<=u[0][11:19]<=t1 and re.search(pat,u[2]):
                cc=x.get('content'); 
                if isinstance(cc,list): cc=' '.join(y.get('text','') for y in cc if isinstance(y,dict))
                print('##',u[0][11:19],u[1],u[2][:200]); print(str(cc)[:n]); print()
