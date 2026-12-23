import json,glob,os,collections,re
B=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
P={p['unit'].replace('agent-',''):p for p in map(json.loads,open('/private/tmp/claude-501/s/993211726063/scratchpad/out/spawns.jsonl'))}
files=glob.glob(B+'*.jsonl')+glob.glob(B+'*/subagents/*.jsonl')+glob.glob(B+'*/subagents/*/*.jsonl')
reads=collections.Counter();agents=collections.defaultdict(set);ctl=0;bytes_=collections.Counter()
for f in files:
    if os.path.getmtime(f)<1797000000-20000000: pass
    res={}
    uses=[]
    for l in open(f,errors='replace'):
        if '2026-12-1' not in l and '2026-12-2' not in l: continue
        if 'carry-over-evaluation.md' not in l and 'coe-' not in l and 'tool_result' not in l: continue
        r=json.loads(l);c=(r.get('message') or {}).get('content')
        if not isinstance(c,list): continue
        for x in c:
            if x.get('type')=='tool_result': res[x['tool_use_id']]=x.get('is_error',False)
            if x.get('type')=='tool_use' and x['name'] in('Read','Bash','mcp__plugin_context-mode_context-mode__ctx_execute','Grep'):
                s=json.dumps(x['input'])
                if r.get('timestamp','')>'2026-12-13T13:17' and re.search(r'(s327/carry-over-evaluation\.md|s327/coe-)',s): uses.append((x['id'],x['name'],s,r['timestamp']))
    for i,n,s,ts in uses:
        if res.get(i) is None or res.get(i): continue
        a=os.path.basename(f)[:-6].replace('agent-','')
        p=P.get(a)
        key=(p['step'],p['role']) if p else (('lead' if '/subagents/' not in f else 'sub?'),ts[:10])
        kind='eval' if 'carry-over-evaluation.md' in s else 'coe-records'
        reads[(key,kind,n)]+=1;agents[(key,kind)].add(a)
agg=collections.Counter();ag=collections.defaultdict(set)
for (key,kind,n),v in reads.items(): agg[(key[0],kind)]+=v
for (key,kind),s in agents.items(): ag[(key[0],kind)]|=s
for k in sorted(agg): print(k,'calls',agg[k],'agents',len(ag[k]))
roles=collections.Counter()
for (key,kind),s in agents.items():
    if kind=='eval': roles[(key[0],key[1])]+=len(s)
print(sorted(roles.items()))
