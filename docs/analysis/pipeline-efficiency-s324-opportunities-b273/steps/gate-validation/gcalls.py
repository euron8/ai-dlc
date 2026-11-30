import json,re,sys
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
SP=int(sys.argv[1])
wins=[json.loads(l) for l in open(O+'segs.jsonl')]
wins=[w for w in wins if w['kind']=='lead' and w['sprint']==SP and w['step'].startswith('gate-validation[') and 'implementation' not in w['step']]
wins.sort(key=lambda w:w['first'])
pat=re.compile(r'gate-run\.sh|gate-checkpoint\.sh|gate-transition\.sh|gate-slice\.sh|snapshot-update|verdict\.sh|adjudicat')
def txt(c):
    if isinstance(c,str): return c
    return ' '.join(y.get('text','') for y in c if isinstance(y,dict))
cache={}
for w in wins:
    u=w['unit']
    if u not in cache:
        cache[u]=[]
        for l in open(P+u+'.jsonl'):
            try: cache[u].append(json.loads(l))
            except: pass
    rows=cache[u]; pend={}
    print('#### %s %s %s..%s'%(w['sprint'],w['step'],w['first'][5:16],w['last'][5:16]))
    for r in rows:
        ts=r.get('timestamp','')
        if not(w['first']<=ts<=w['last']): continue
        c=(r.get('message') or {}).get('content')
        if not isinstance(c,list): continue
        for x in c:
            if x.get('type')=='tool_use' and x['name']=='Bash':
                cmd=x['input'].get('command','')
                if pat.search(cmd): pend[x['id']]=(ts,cmd.replace('\n',' ; ')[:150])
            elif x.get('type')=='tool_result' and x.get('tool_use_id') in pend:
                t,cmd=pend.pop(x['tool_use_id'])
                res=txt(x.get('content')).replace('\n',' | ')
                print(t[11:19],'ERR' if x.get('is_error') else '   ',cmd,'=>',res[:230])
