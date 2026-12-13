import json,glob,re,collections,datetime as dt
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
T=lambda s: dt.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
us=[json.loads(l) for l in open(O+'units.jsonl')]
den=collections.defaultdict(list); adv=collections.Counter(); steer=collections.Counter()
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
            if x.get('type')=='tool_use':
                uses[x['id']]=(x['name'],x['input'].get('command','') if x['name']=='Bash' else '',d.get('timestamp'))
                if x['name']=='mcp__advisor__consult' or x['name']=='advisor': adv[u['sprint']]+=1
            if x.get('type')=='tool_result' and x.get('tool_use_id') in uses:
                nm,cmd,ts=uses.pop(x['tool_use_id'])
                t=x.get('content'); t=t if isinstance(t,str) else ' '.join(y.get('text','') for y in t if isinstance(y,dict))
                if nm=='Bash' and re.search(r'gate-run|gate-checkpoint|gate-transition',cmd) and re.search(r'advisor',t[:600],re.I) and re.search(r'deni|block|must|before',t[:600],re.I): den[u['sprint']].append((ts,cmd[:80]))
                if re.search(r'steering.budget|steering-budget',t[:400],re.I) and re.search(r'den|refus',t[:400],re.I): steer[u['sprint']]+=1
for s in (324,325,326): print(s,'advisor calls',adv[s],'advisor-gate-ish denials on gate cmds',len(den[s]),'steering denies',steer[s])
