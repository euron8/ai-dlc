import json,collections
D='/private/tmp/claude-501/s/993211726063/scratchpad/tokens-subagent.W32KnP/'
use={};res={};it=collections.defaultdict(int);mcp=0
for l in open(D+'spawns_x.jsonl'):
    r=json.loads(l)
    if r['sprint']!=327: continue
    mx={}
    for line in open(r['path']):
        o=json.loads(line)
        if o.get('type')!='assistant' or o.get('timestamp','')[:19]>'2026-12-23T06:00:00': continue
        m=o['message']
        for b in m['content']:
            if b.get('type')=='server_tool_use' and b.get('name')=='advisor': use[b['id']]=r['unit']
            if b.get('type')=='advisor_tool_result': res[b['tool_use_id']]=b.get('content',{}).get('type')
            if b.get('type')=='tool_use' and 'advisor' in b.get('name',''): mcp+=1
        n=sum(x.get('type')=='advisor_message' for x in m['usage'].get('iterations') or [])
        mx[m['id']]=n
    it[r['unit']]=sum(mx.values())
print('server uses',len(use),'results',collections.Counter(res.values()),'iterations',sum(it.values()),'mcp',mcp)
