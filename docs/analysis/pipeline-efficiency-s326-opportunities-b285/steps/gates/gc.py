import json,glob,re,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
us=[json.loads(l) for l in open(O+'units.jsonl')]
pats={'gate-run arms':r'gate-run\.sh\s+arms','gate-run close':r'gate-run\.sh\s+close','gate-run other':r'gate-run\.sh\s+(?!arms|close)\w+','checkpoint record':r'gate-checkpoint\.sh\s+record','checkpoint close':r'gate-checkpoint\.sh\s+(close|--close)','gate-transition':r'gate-transition\.sh','gate-slice':r'gate-slice\.sh','join-shards merge':r'--merge','gate-adjud mint':r'gate-adjudication\.sh\s+(mint|open)|gate-nonce'}
cnt=collections.defaultdict(collections.Counter); ref=collections.defaultdict(collections.Counter)
seen=0
for u in us:
    if u['kind']!='lead' or u['sprint'] not in (324,325,326): continue
    f=glob.glob('/Users/n8/.claude/projects/-Users-n8-git-graph/'+u['unit']+'.jsonl')
    if not f: continue
    seen+=1
    uses={}
    for l in open(f[0]):
        try:d=json.loads(l)
        except: continue
        c=d.get('message',{}).get('content')
        if not isinstance(c,list): continue
        for x in c:
            if x.get('type')=='tool_use' and x['name']=='Bash':
                uses[x['id']]=x['input'].get('command','')
            if x.get('type')=='tool_result' and x.get('tool_use_id') in uses:
                cmd=uses.pop(x['tool_use_id']); 
                if x.get('is_error'): continue
                t=x.get('content'); t=t if isinstance(t,str) else ' '.join(y.get('text','') for y in t if isinstance(y,dict))
                for k,p in pats.items():
                    if re.search(p,cmd):
                        cnt[u['sprint']][k]+=1
                        if re.search(r'REFUSED|DENIED|refus',t[:400]): ref[u['sprint']][k]+=1
print('lead units read',seen)
for s in (324,325,326): print(s,{k:(cnt[s][k],ref[s][k]) for k in pats})
