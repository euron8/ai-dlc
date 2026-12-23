import json,glob,os,collections,re
B=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
files=glob.glob(B+'*/subagents/*.jsonl')+glob.glob(B+'*/subagents/*/*.jsonl')+glob.glob(B+'*.jsonl')
tot=0;n=0;ag=collections.Counter();whole=0;sr=collections.Counter()
for f in files:
    uses={}
    for l in open(f,errors='replace'):
        if 'tool_use_id' not in l and 'carry-over-evaluation.md' not in l: continue
        r=json.loads(l);c=(r.get('message') or {}).get('content')
        if not isinstance(c,list): continue
        for x in c:
            if x.get('type')=='tool_use' and 's327/carry-over-evaluation.md' in json.dumps(x['input']) and x['name']!='Edit' and x['name']!='Write' and r.get('timestamp','')>'2026-12-13T13:17':
                uses[x['id']]=x['name']
            if x.get('type')=='tool_result' and x.get('tool_use_id') in uses and not x.get('is_error'):
                s=x.get('content');s=s if isinstance(s,str) else ''.join(y.get('text','') for y in s if isinstance(y,dict))
                b=len(s.encode());tot+=b;n+=1;ag[f]+=b;sr[uses[x['tool_use_id']]]+=1
v=sorted(ag.values())
print('calls',n,'bytes',tot,'agents',len(ag),'median',v[len(v)//2],'agents>100KB',sum(1 for b in v if b>100000),sum(b for b in v if b>100000),sr)
