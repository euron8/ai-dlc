import json,collections,re
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
wins=[json.loads(l) for l in open(O+'segs.jsonl')]
wins=[w for w in wins if w['kind']=='lead' and w['sprint'] in (322,323,324) and w['step'].startswith('gate-validation[') and 'implementation' not in w['step'] and 'handoff' not in w['step']]
PAT=re.compile(r'(gate-validation\.md|_gate-procedures\.md|extensions/checks/[^/]+\.md|enforcement-map\.yaml|gate-run\.sh|gates/[a-z0-9-]+\.arms)$')
out=collections.defaultdict(lambda:collections.defaultdict(lambda:[0,0]))
cache={}
for w in wins:
    u=w['unit']
    if u not in cache:
        cache[u]=[]
        for l in open(P+u+'.jsonl'):
            try: cache[u].append(json.loads(l))
            except: pass
    uses={}
    for r in cache[u]:
        ts=r.get('timestamp','')
        if not(w['first']<=ts<=w['last']): continue
        c=(r.get('message') or {}).get('content')
        if not isinstance(c,list): continue
        for x in c:
            if x.get('type')=='tool_use' and x['name']=='Read':
                m=PAT.search(x['input'].get('file_path',''))
                if m: uses[x['id']]=m.group(1).split('/')[-1]
            elif x.get('type')=='tool_result' and x.get('tool_use_id') in uses:
                if x.get('is_error'): continue
                cc=x.get('content'); n=len(cc) if isinstance(cc,str) else sum(len(y.get('text','')) for y in cc if isinstance(y,dict))
                o=out[(w['sprint'])][uses[x['tool_use_id']]]; o[0]+=1; o[1]+=n
for s in sorted(out):
    print(s,{f:(v[0],round(v[1]/1000)) for f,v in out[s].items()})
