import json,re
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
wins=[json.loads(l) for l in open(O+'segs.jsonl')]
wins=[w for w in wins if w['kind']=='lead' and w['sprint']==324 and w['step'].startswith('gate-validation[') and 'implementation' not in w['step']]
wins.sort(key=lambda w:w['first'])
def txt(c):
    if isinstance(c,str): return c
    return '\n'.join(y.get('text','') for y in c if isinstance(y,dict))
seen=set()
cache={}
for w in wins:
    u=w['unit']
    if u not in cache:
        cache[u]=[]
        for l in open(P+u+'.jsonl'):
            try: cache[u].append(json.loads(l))
            except: pass
    for r in cache[u]:
        ts=r.get('timestamp','')
        if not(w['first']<=ts<=w['last']): continue
        c=(r.get('message') or {}).get('content')
        if not isinstance(c,list): continue
        for x in c:
            if x.get('type')=='tool_result':
                t=txt(x.get('content'))
                for line in t.split('\n'):
                    if re.match(r'(GATE-RUN |GATE-RESULT \S+ (FAIL|SKIP) |REMEDY )',line):
                        key=(ts[:16],line[:100])
                        if key in seen: continue
                        seen.add(key); print(ts[5:19],w['step'][16:-1][:8],line[:260])
