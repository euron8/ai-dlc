import json,sys
f=sys.argv[1]; lo=sys.argv[2]; hi=sys.argv[3]
asks={};res={}
for l in open(f):
    try:o=json.loads(l)
    except: continue
    ts=o.get('timestamp')
    if not ts or ts<lo or ts>hi: continue
    c=(o.get('message') or {}).get('content')
    if not isinstance(c,list): continue
    for b in c:
        if b.get('type')=='tool_use' and b['name']=='AskUserQuestion':
            asks[b['id']]=(ts,[ (q['header'],len(q['question']),[ (op['label']) for op in q['options']]) for q in b['input']['questions']])
        if b.get('type')=='tool_result' and b.get('tool_use_id') in asks or (b.get('type')=='tool_result' and b.get('tool_use_id') in asks):
            res[b['tool_use_id']]=(ts,b.get('is_error'),str(b.get('content'))[:600])
for i,(ts,q) in asks.items():
    print('ASK',ts,q)
    print('  ->',res.get(i))
