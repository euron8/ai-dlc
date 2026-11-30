import sys,json,glob,os
f=glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/666051b8*.jsonl'))[0]
last=[]
comp=[]
for l in open(f):
    try:d=json.loads(l)
    except: continue
    ts=d.get('timestamp','')
    if ts<'2026-11-29T18:30': continue
    if d.get('isCompactSummary') or (d.get('type')=='system' and 'compact' in json.dumps(d)[:300].lower()): comp.append((ts[11:19],d.get('type'),str(d.get('subtype'))))
    m=d.get('message') or {}
    if m.get('role')=='assistant' and isinstance(m.get('content'),list):
        for x in m['content']:
            if isinstance(x,dict) and x.get('type')=='text' and x['text'].strip(): last.append((ts[11:19],x['text']))
print('compaction markers',comp[:8])
for t,x in last[-3:]: print('###',t,len(x)); print(x[:2500])
