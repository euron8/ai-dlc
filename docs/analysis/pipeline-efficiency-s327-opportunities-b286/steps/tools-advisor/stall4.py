import json,glob,os,re,collections
ROOT=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
for lo,hi,lab in (('2026-12-12T19:46','2026-12-23T06','s327'),('2026-09-26','2026-12-12T19:46','before-s327(control)')):
    k=collections.Counter(); ex=[]
    for p in glob.glob(ROOT+'/*.jsonl')+glob.glob(ROOT+'/*/subagents/*.jsonl'):
        for raw in open(p,errors='replace'):
            if 'STALLED' not in raw and 'NON-DELIVERY' not in raw and 'WAITING   ' not in raw: continue
            r=json.loads(raw); t=r.get('timestamp','')
            if not (lo<t<hi): continue
            co=(r.get('message') or {}).get('content')
            for b in co if isinstance(co,list) else []:
                if b.get('type')!='tool_result': continue
                s=b['content'] if isinstance(b['content'],str) else ' '.join(x.get('text','') for x in b['content'])
                for name,pat in (('TEAMMATE STALLED',r'^TEAMMATE STALLED[^\n]*'),('NON-DELIVERY',r'^NON-DELIVERY [^\n]*'),('WAITING',r'^WAITING   [^\n]*')):
                    m=re.findall(pat,s,re.M)
                    if m:
                        k[name]+=len(m)
                        if name!='WAITING': ex.append((t[:16],os.path.basename(p)[:10],m[0][:170]))
    print(lab,dict(k)); 
    if lab=='s327':
        for e in ex[:12]: print(*e)
