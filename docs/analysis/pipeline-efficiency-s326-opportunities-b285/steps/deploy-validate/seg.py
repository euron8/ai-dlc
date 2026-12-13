import json
for l in open('segs.jsonl'):
    d=json.loads(l)
    if d['sprint'] in (325,326) and d['step']=='deploy-validate':
        print(d['unit'][:36],d['sess'][:8],d['kind'],d['first'],d['last'],round(d['active']/60,1),round(d['op_wait']/60,1),round(d['agent_wait']/60,1),d['humans'],d['compactions'],d['lines'])
