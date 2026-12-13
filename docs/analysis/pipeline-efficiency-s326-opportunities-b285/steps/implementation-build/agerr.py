import json,glob,os,collections,re
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
for SPR in (324,325,326):
    sess=set()
    for l in open(O+'spawns.jsonl'):
        r=json.loads(l)
        if r['sprint']==SPR: sess.add(r['sess'][:8])
    files=[f for f in glob.glob(H+'*.jsonl') if f.split('/')[-1][:8] in sess]
    tot=0; err=0; reasons=collections.Counter(); roles=collections.Counter()
    for f in files:
        pend={}
        for l in open(f):
            try: r=json.loads(l)
            except: continue
            c=(r.get('message') or {}).get('content')
            if not isinstance(c,list): continue
            for b in c:
                if b.get('type')=='tool_use' and b['name']=='Agent': pend[b['id']]=b['input']; tot+=1
                if b.get('type')=='tool_result' and b.get('tool_use_id') in pend and b.get('is_error'):
                    err+=1
                    t=b.get('content'); t=' '.join(x.get('text','') for x in t if isinstance(x,dict)) if isinstance(t,list) else str(t)
                    k='Deliverable' if 'Deliverable' in t else ('no line of its plan' if 'plan' in t else t[:70].replace('\n',' '))
                    reasons[k]+=1; roles[pend[b['tool_use_id']].get('subagent_type')]+=1
    print(SPR,'Agent calls',tot,'errored',err,dict(reasons.most_common(5)),dict(roles.most_common(6)))
