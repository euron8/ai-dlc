import json,sys
# res.py file start end maxlen nameFilter
f,st,en,ml=sys.argv[1:5]; nf=sys.argv[5] if len(sys.argv)>5 else ''
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
calls={}
for l in open(P+f):
    try: o=json.loads(l)
    except: continue
    ts=o.get('timestamp','')
    c=o.get('message',{}).get('content')
    if not isinstance(c,list): continue
    for b in c:
        if b.get('type')=='tool_use' and st<=ts<en: calls[b['id']]=(ts,b['name'],json.dumps(b['input'])[:200])
        elif b.get('type')=='tool_result' and b['tool_use_id'] in calls:
            ts0,n,inp=calls[b['tool_use_id']]
            cc=b.get('content')
            if isinstance(cc,list): cc=' '.join(x.get('text','') for x in cc if isinstance(x,dict))
            if nf in inp or nf in n:
                print('##',ts0[11:19],n,'err' if b.get('is_error') else '',inp[:120]); print(str(cc)[:int(ml)])
