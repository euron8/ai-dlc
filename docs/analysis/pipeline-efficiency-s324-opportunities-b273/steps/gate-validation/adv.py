import json,collections,datetime
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
wins=[json.loads(l) for l in open(O+'segs.jsonl')]
wins=[w for w in wins if w['kind']=='lead' and w['sprint'] in (323,324) and w['step'].startswith('gate-validation[') and 'implementation' not in w['step'] and 'handoff' not in w['step']]
def ts(s): return datetime.datetime.strptime(s[:19],'%Y-%m-%dT%H:%M:%S')
cache={}; res=collections.defaultdict(lambda:[0,0.0,0,0])
for w in wins:
    u=w['unit']
    if u not in cache:
        cache[u]=[]
        for l in open(P+u+'.jsonl'):
            try: cache[u].append(json.loads(l))
            except: pass
    pend={}
    for r in cache[u]:
        t=r.get('timestamp','')
        if not(w['first']<=t<=w['last']): continue
        c=(r.get('message') or {}).get('content')
        if not isinstance(c,list): continue
        for x in c:
            if x.get('type')=='tool_use' and 'advisor' in x['name']: pend[x['id']]=t
            elif x.get('type')=='tool_result' and x.get('tool_use_id') in pend:
                t0=pend.pop(x['tool_use_id']); k=(w['sprint'],w['step'][16:-1])
                res[k][0]+=1; res[k][1]+=(ts(t)-ts(t0)).total_seconds()/60
                if x.get('is_error'): res[k][2]+=1
for k in sorted(res): print(k,res[k][0],'calls',round(res[k][1],1),'min fg, errors',res[k][2])
tot=collections.defaultdict(lambda:[0,0.0])
for k,v in res.items(): tot[k[0]][0]+=v[0]; tot[k[0]][1]+=v[1]
print({k:(v[0],round(v[1],1)) for k,v in tot.items()})
