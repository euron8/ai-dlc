import json,collections,datetime
D='/private/tmp/claude-501/s/993211726063/scratchpad/tokens-subagent.W32KnP/'
def ts(x): return datetime.datetime.fromisoformat(x.replace('Z','+00:00')).timestamp()
for s in (325,326,327):
    use={};res={};codes=collections.Counter();lat=collections.defaultdict(float);day=collections.Counter();nores=0
    for l in open(D+'spawns_x.jsonl'):
        r=json.loads(l)
        if r['sprint']!=s: continue
        prev=None
        for line in open(r['path']):
            o=json.loads(line)
            if o.get('timestamp','')[:19]>'2026-12-23T06:00:00': continue
            if o.get('type')=='assistant':
                for b in o['message']['content']:
                    if b.get('type')=='server_tool_use' and b.get('name')=='advisor': use[b['id']]=(ts(o['timestamp']),o['timestamp'][:10])
                    if b.get('type')=='advisor_tool_result':
                        c=b.get('content',{}); k=c.get('type'); u=use.get(b['tool_use_id'])
                        res[b['tool_use_id']]=k
                        if u: lat[k]+=ts(o['timestamp'])-u[0]
                        if k.endswith('error'): codes[c.get('error_code')]+=1; day[u[1] if u else '?']+=1
    print(s,'uses',len(use),dict(collections.Counter(res.values())),'noresult',len(use)-len(res),'codes',dict(codes),'lat s',{k:round(v) for k,v in lat.items()},'err days',dict(day))
