import json,re,sys
f,t0,t1,pat,n=sys.argv[1],sys.argv[2],sys.argv[3],sys.argv[4],int(sys.argv[5])
for l in open(f):
    d=json.loads(l); ts=d.get('timestamp','')
    if not(t0<=ts<=t1): continue
    m=d.get('message')
    if not isinstance(m,dict) or d.get('type')!='assistant': continue
    c=m.get('content')
    if not isinstance(c,list): continue
    for b in c:
        if b.get('type')=='tool_use' and b['name']=='Bash':
            cm=b['input'].get('command','')
            if re.search(pat,cm): print(ts[11:19],cm[:n].replace('\n',' '));print()
