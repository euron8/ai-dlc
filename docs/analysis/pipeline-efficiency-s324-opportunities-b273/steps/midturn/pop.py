import json,collections,sys
S='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/units.jsonl'
R='/Users/n8/.claude/projects/-Users-n8-git-graph/'
WIN={323:('2026-11-12T13:45:38','2026-11-20T04:17:36'),324:('2026-11-20T04:17:36','2026-11-29T22:00:00')}
units=[json.loads(l) for l in open(S)]
leads=[u for u in units if u['kind']=='lead' and u['sprint'] in (323,324)]
res={}
kinds=collections.Counter()
for sp in (323,324):
    lo,hi=WIN[sp]
    qh=qo=0; uh=0; uall=0; qother=collections.Counter(); sess=0; qhs=[]
    for u in leads:
        if u['sprint']!=sp: continue
        sess+=1
        for l in open(R+u['sess']+'.jsonl'):
            try:d=json.loads(l)
            except: continue
            ts=(d.get('timestamp') or '')[:19]
            if not (lo<=ts<=hi): continue
            a=d.get('attachment')
            if d.get('type')=='attachment' and isinstance(a,dict) and a.get('type')=='queued_command':
                k=(a.get('origin') or {}).get('kind','<none>')
                pr=a.get('prompt')
                if k=='human':
                    qh+=1; qhs.append((ts,u['sess'][:8],type(pr).__name__,str(pr)[:50]))
                else: qother[k]+=1
            if d.get('type')=='user':
                c=(d.get('message') or {}).get('content')
                txts=[c] if isinstance(c,str) else [b.get('text','') for b in (c or []) if isinstance(b,dict) and b.get('type')=='text']
                for t in txts:
                    uall+=1
                    if not (t.startswith('Stop hook feedback:') or t.startswith('<task-notif')): uh+=1
    print(sp,'sessions',sess,'queued human',qh,'queued non-human',dict(qother),'user text all',uall,'user text route-hu',uh)
    json.dump(qhs,open(sys.argv[1]+'/qh%d.json'%sp,'w'))
