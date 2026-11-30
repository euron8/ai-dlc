import json,re,sys,collections
f=sys.argv[1];lo=sys.argv[2];hi=sys.argv[3]
uses={};res={}
cnt=collections.Counter()
for l in open(f):
    try:o=json.loads(l)
    except: continue
    ts=o.get('timestamp')
    if not ts or ts<lo or ts>hi: continue
    c=(o.get('message') or {}).get('content')
    if not isinstance(c,list): continue
    for b in c:
        if b.get('type')=='tool_use' and b['name']=='Bash':
            cmd=b['input'].get('command','')
            for pat in ('gate-run','requirements-bookkeeping.sh --precheck','requirements-bookkeeping.sh --rederive','requirements-bookkeeping.sh --mirror-lr','requirements-bookkeeping.sh --seal','validate-spec-join','merge-adversarial-shards','partition-subject','verdict.sh','validate-escalation-status-vocabulary','validate-locked-anchor','git commit'):
                if pat in cmd: cnt[pat]+=1
            if 'requirements-bookkeeping.sh --precheck' in cmd: uses[b['id']]=(ts,cmd[:80])
        if b.get('type')=='tool_result' and b.get('tool_use_id') in uses:
            t=b.get('content')
            if isinstance(t,list): t=' '.join(x.get('text','') for x in t if isinstance(x,dict))
            res[b['tool_use_id']]=(ts,str(t))
print(dict(cnt))
for i,(ts,cmd) in uses.items():
    r=res.get(i,(None,''))[1]
    k=collections.Counter(re.findall(r'PRECHECK (\w+)',r))
    print(ts[11:16],dict(k),'clean' if 'PRECHECK clean' in r else '')
