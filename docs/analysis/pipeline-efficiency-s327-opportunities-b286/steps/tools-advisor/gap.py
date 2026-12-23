import json,glob,os,datetime as dt
p=glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/*/subagents/agent-a2acae652804308a5.jsonl'))[0]
prev=None; g=[]
for raw in open(p):
    r=json.loads(raw); t=r.get('timestamp')
    if not t: continue
    x=dt.datetime.fromisoformat(t.replace('Z','+00:00')).timestamp()
    m=r.get('message') or {}; c=m.get('content')
    d=(r.get('type'), r.get('subtype'), [b.get('type')+':'+str(b.get('name','')) for b in c] if isinstance(c,list) else str(c)[:80])
    if prev and x-prev[0]>120: g.append((round(x-prev[0]), prev[1], '->', d, t[11:19], str(r.get('error') or '')[:150]))
    prev=(x,d)
for e in g: print(*e)
