import json,glob,os,re,collections,datetime as dt
ROOT=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
C=[json.loads(l) for l in open('calls.jsonl')]
W=[c for c in C if c['name']=='Bash' and 'wait-for-deliverable' in c['cmd']]
ids={}
paths={}
for p in glob.glob(ROOT+'/*.jsonl')+glob.glob(ROOT+'/*/subagents/*.jsonl'):
    paths[os.path.basename(p)[:-6]]=p
res=collections.Counter(); ex=[]
units=collections.defaultdict(list)
for c in W: units[c['unit']].append(c)
n=0
for u,l in units.items():
    want={}
    txt=open(paths[u],errors='replace')
    for raw in txt:
        if 'STALLED' not in raw: continue
        r=json.loads(raw); t=r.get('timestamp','')
        if not ('2026-12-12T19:46'<t<'2026-12-23T06'): continue
        co=(r.get('message') or {}).get('content')
        if isinstance(co,list):
            for b in co:
                if b.get('type')=='tool_result':
                    s=b['content'] if isinstance(b['content'],str) else ' '.join(x.get('text','') for x in b['content'])
                    for m in re.finditer(r'^STALLED[^\n]*',s,re.M): ex.append((t,u[:10],m.group(0)[:230]))
        elif isinstance(co,str) or r.get('type')=='queue-operation':
            s=co if isinstance(co,str) else r.get('content','')
            for m in re.finditer(r'^STALLED[^\n]*',s or '',re.M): ex.append((t,u[:10],'(notif) '+m.group(0)[:230]))
print('waits',len(W),'sum s',round(sum(c['e']-c['s'] for c in W if c['e'])),'bg',sum(c['bg'] for c in W),'err',sum(bool(c['err']) for c in W),'lead',sum(c['lead'] for c in W))
print('STALLED lines',len(ex))
for e in ex: print(*e)
# control: DELIVERED lines in wait results heads
print('control wait results containing DELIVERED:',sum('DELIVERED' in c['rhead'] for c in W))
