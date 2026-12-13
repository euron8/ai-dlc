import json,sys,re,collections
f,t0,t1=sys.argv[1:4]
paired={}
res=set()
rows=[]
for l in open(f):
    try:d=json.loads(l)
    except: continue
    m=d.get('message') or {}; c=m.get('content')
    if not isinstance(c,list): continue
    for b in c:
        if not isinstance(b,dict): continue
        if b.get('type')=='tool_use': paired[b['id']]=(d.get('timestamp',''),b['name'],json.dumps(b['input']))
        elif b.get('type')=='tool_result' and b.get('tool_use_id') in paired and not b.get('is_error'):
            res.add(b['tool_use_id'])
sub=collections.Counter(); 
for i in res:
    ts,n,inp=paired[i]
    if not(t0<=ts[:16]<=t1):continue
    for mm in re.finditer(r'deploy-validate-run\.sh[ \\"]+([a-z-]+)',inp):
        sub[(n,mm.group(1))]+=1
print(sorted(sub.items()))
