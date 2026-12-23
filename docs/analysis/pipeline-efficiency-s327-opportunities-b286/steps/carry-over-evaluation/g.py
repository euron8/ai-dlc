import json,glob,os,collections,re,subprocess as sp
S='/private/tmp/claude-501/s/993211726063/scratchpad/'
# 2 dollar basis
for d in('out','outoff'):
    P=[json.loads(l) for l in open(S+d+'/spawns.jsonl')]
    for s in(325,327):
        x=[p for p in P if p['sprint'] in(s,'s%d'%s) and 'carry-over' in p['step']]
        print(d,s,len(x),round(sum(p['usd'] for p in x),1))
# 3 lead calls from classes.jsonl
C=[json.loads(l) for l in open(S+'out/classes.jsonl')]
print('classes keys',list(C[0].keys()))
for s in(325,327):
    x=[c for c in C if c.get('sprint') in(s,'s%d'%s) and 'carry-over' in str(c.get('step'))]
    print(s,'rows',len(x),{k:sum(c[k] for c in x if isinstance(c.get(k),(int,float))) for k in ('calls','n') if k in x[0]})
B=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
f=glob.glob(B+'fb59fa3a*.jsonl')[0]
res={}
rows=[json.loads(l) for l in open(f)]
for r in rows:
    c=(r.get('message') or {}).get('content')
    for x in c if isinstance(c,list) else []:
        if x.get('type')=='tool_result':
            t=x.get('content');res[x['tool_use_id']]=(r.get('timestamp',''),t if isinstance(t,str) else ' '.join(y.get('text','') for y in t if isinstance(y,dict)))
for r in rows:
    c=(r.get('message') or {}).get('content');ts=r.get('timestamp','')
    if not ts.startswith('2026-12-13'): continue
    for x in c if isinstance(c,list) else []:
        if x.get('type')=='tool_use' and x['name']=='Bash' and re.search(r'--carry-plan|--subjects',x['input'].get('command','')) and 'grep' not in x['input']['command'].split('validate')[0]:
            rt,t=res.get(x['id'],('',''))
            print('CARRYCMD',ts[11:19],rt[11:19],x['input'].get('run_in_background'),re.findall(r'--carry-plan|--subjects',x['input']['command']),re.findall(r'(?m)^(CARRY .{0,60}|UNCARRIED-COUNT \d+|REFUSED.{0,120})',t)[:4])
    if r.get('type')=='user' and isinstance(c,str) and 'task-notification' in c and re.search(r'(?i)subject|carry',c): print('NOTIF',ts[11:19],c[c.find('<summary>'):][:120])
