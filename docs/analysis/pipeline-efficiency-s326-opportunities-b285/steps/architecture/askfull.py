import json,sys
f,lo=sys.argv[1:3]
for l in open(f):
    d=json.loads(l)
    if d.get('type')=='assistant' and isinstance(d['message'].get('content'),list):
        for b in d['message']['content']:
            if b.get('type')=='tool_use' and b['name']=='AskUserQuestion' and d['timestamp'].startswith(lo):
                for q in b['input']['questions']:
                    print(d['timestamp']); print(q['question'][:1500]); 
                    for o in q['options']: print('  -',o['label'][:120])
