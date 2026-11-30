import json
P='/Users/n8/.claude/projects/-Users-n8-git-graph/666051b8-2c10-44a4-9995-92e2778e6991.jsonl'
ids={}
for l in open(P):
    try:o=json.loads(l)
    except: continue
    ts=o.get('timestamp','')
    c=o.get('message',{}).get('content')
    if not isinstance(c,list): continue
    for b in c:
        if b.get('type')=='tool_use' and b['name']=='AskUserQuestion' and '2026-11-29T05:4'<=ts<'2026-11-29T05:5':
            ids[b['id']]=1; print(ts, json.dumps(b['input'])[:2200])
        if b.get('type')=='tool_result' and b['tool_use_id'] in ids:
            cc=b.get('content'); 
            if isinstance(cc,list): cc=' '.join(x.get('text','') for x in cc if isinstance(x,dict))
            print(ts,'RESULT',str(cc)[:500])
