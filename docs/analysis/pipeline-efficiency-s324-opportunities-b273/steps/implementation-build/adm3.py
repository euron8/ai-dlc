import json,glob,os,re,collections
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
meta={}
for l in open(O+'spawns.jsonl'):
    r=json.loads(l)
    if r['sprint']==324: meta[r['unit']]=r
ev=collections.defaultdict(list)
for f in glob.glob(H+'*/subagents/agent-*.jsonl'):
    u=f.split('/')[-1][:-6]
    if u not in meta: continue
    for l in open(f):
        if 'admission:' not in l: continue
        r=json.loads(l)
        if r.get('type')!='user': continue
        c=r['message'].get('content')
        if not isinstance(c,list): continue
        for b in c:
            if b.get('type')!='tool_result': continue
            t=b.get('content'); t=' '.join(x.get('text','') for x in t if isinstance(x,dict)) if isinstance(t,list) else str(t)
            if 'predicate:' in t and 'admission: REFUSED' in t: ev[u].append((r['timestamp'],'REFUSED'))
            elif 'admission: ADMITTED' in t and 'predicate' not in t[:0]: ev[u].append((r['timestamp'],'ADMITTED'))
for u,e in sorted(ev.items(),key=lambda x:x[1][0]):
    if not any(k=='REFUSED' for _,k in e): continue
    m=meta[u]; e.sort()
    print(m['role'],m['description'][:40],'life=%.0f'%m['minutes'],' '.join(t[11:19]+k[0] for t,k in e))
