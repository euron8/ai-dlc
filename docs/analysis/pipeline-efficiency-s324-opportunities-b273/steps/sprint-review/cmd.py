import json,sys
f,ts0,n=sys.argv[1:4]
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'+f
for l in open(P):
    try:o=json.loads(l)
    except: continue
    ts=o.get('timestamp','')
    c=o.get('message',{}).get('content')
    if not isinstance(c,list): continue
    for b in c:
        if b.get('type')=='tool_use' and ts.startswith(ts0):
            print(ts, b['name'], (b['input'].get('command') or json.dumps(b['input']))[:int(n)])
