import json,glob,re,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
us=[json.loads(l) for l in open(O+'units.jsonl')]
C=collections.defaultdict(collections.Counter); N=collections.Counter(); first=collections.defaultdict(dict)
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
            if x.get('type')=='tool_use' and x['name'] in('Agent','Task'): uses[x['id']]=x['input']; N[u['sprint']]+=1
            if x.get('type')=='tool_result' and x.get('tool_use_id') in uses:
                inp=uses.pop(x['tool_use_id'])
                t=x.get('content'); t=t if isinstance(t,str) else ' '.join(y.get('text','') for y in t if isinstance(y,dict))
                if re.search(r'dispatch guard: refused',t[:300]):
                    role=inp.get('subagent_type','?')
                    m=re.search(r'because ([^.:`]{0,70})',t)
                    cls=re.sub(r'`[^`]*`|\d+','#',m.group(1))[:60] if m else '?'
                    C[u['sprint']][(role,cls)]+=1
                    if u['sprint']==326 and role in('qa','code-reviewer-escalated') and len(first)<1: first[1]=t[:420]
for s in (324,325,326):
    print('==',s,'Agent calls',N[s],'refused',sum(C[s].values()))
    for k,v in C[s].most_common(9): print(' ',v,k)

print(first)
