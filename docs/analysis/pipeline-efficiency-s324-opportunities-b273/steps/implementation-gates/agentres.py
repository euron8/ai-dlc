import json,sys,collections
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
T='/Users/n8/.claude/projects/-Users-n8-git-graph/'
a,b=sys.argv[1],sys.argv[2]
pat=sys.argv[3]
leads=[json.loads(l) for l in open(O+'units.jsonl')]
leads=[u for u in leads if u['kind']=='lead' and u['sprint']==324 and u['last']>=a and u['first']<=b]
for u in leads:
    pend={}
    for l in open(T+u['unit']+'.jsonl',errors='replace'):
        try: r=json.loads(l)
        except: continue
        ts=r.get('timestamp') or ''
        c=(r.get('message') or {}).get('content')
        if not isinstance(c,list): continue
        for x in c:
            if x.get('type')=='tool_use' and x['name']=='Agent' and a<=ts<=b and pat in x['input'].get('description',''):
                pend[x['id']]=(ts,x['input'].get('description'),x['input'].get('run_in_background'))
            if x.get('type')=='tool_result' and x.get('tool_use_id') in pend:
                t0,d,bg=pend.pop(x['tool_use_id'])
                ct=x.get('content')
                if isinstance(ct,list): ct=' '.join(y.get('text','') for y in ct if isinstance(y,dict))
                print(t0[11:23],'->',ts[11:23],d,'bg',bg,'|',str(ct)[:300].replace('\n',' '))
