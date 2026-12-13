import json,glob,re,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
us=[json.loads(l) for l in open(O+'units.jsonl')]
C=collections.defaultdict(collections.Counter); EX=collections.defaultdict(dict)
for u in us:
    if u['kind']!='lead' or u['sprint'] not in (324,325,326): continue
    f=glob.glob('/Users/n8/.claude/projects/-Users-n8-git-graph/'+u['unit']+'.jsonl')
    if not f: continue
    uses={}
    for l in open(f[0]):
        try:d=json.loads(l)
        except: continue
        c=d.get('message',{}).get('content')
        if not isinstance(c,list): continue
        for x in c:
            if x.get('type')=='tool_use' and x['name']=='Bash': uses[x['id']]=x['input'].get('command','')
            if x.get('type')=='tool_result' and x.get('tool_use_id') in uses:
                cmd=uses.pop(x['tool_use_id'])
                if 'gate-transition.sh' not in cmd or x.get('is_error'): continue
                t=x.get('content'); t=t if isinstance(t,str) else ' '.join(y.get('text','') for y in t if isinstance(y,dict))
                m=re.search(r'REFUSED[^\n]{0,160}',t)
                if m:
                    k=re.sub(r'[0-9a-f]{7,}|\d+','#',m.group(0)); k=re.sub(r'REFUSED (by the budget|[a-z0-9-]+).*',lambda z:'REFUSED '+z.group(1),k)
                    C[u['sprint']][k]+=1
for s in (324,325,326):
    print('==',s,sum(C[s].values()))
    for k,v in C[s].most_common(8): print(v,k)
