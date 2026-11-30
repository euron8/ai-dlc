import json,glob,os,sys
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
T='/Users/n8/.claude/projects/-Users-n8-git-graph/'
leads=[json.loads(l) for l in open(O+'units.jsonl')]
leads=[u for u in leads if u['sprint']==324 and u['kind']=='lead']
for u in leads:
    f=T+u['unit']+'.jsonl'
    if not os.path.exists(f): print('missing',f); continue
    pend={}
    for l in open(f,errors='replace'):
        try: r=json.loads(l)
        except: continue
        m=r.get('message') or {}
        c=m.get('content')
        if not isinstance(c,list): continue
        for b in c:
            if b.get('type')=='tool_use' and b.get('name')=='AskUserQuestion':
                q=b['input'].get('questions',[{}])[0]
                pend[b['id']]=(r.get('timestamp'),q.get('question','')[:260].replace('\n',' '))
            if b.get('type')=='tool_result' and b.get('tool_use_id') in pend:
                ts,q=pend.pop(b['tool_use_id'])
                ct=b.get('content');
                if isinstance(ct,list): ct=' '.join(x.get('text','') for x in ct if isinstance(x,dict))
                print(u['unit'][:8],ts[5:16],'|',q,'=>',str(ct)[:160].replace('\n',' '))
