import json,glob
from datetime import datetime
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
f=glob.glob(P+'e0e421e9*.jsonl')[0]
def p(x): return datetime.fromisoformat(x.replace('Z','+00:00'))
tu={};rs={}
for l in open(f):
    d=json.loads(l);m=d.get('message');ts=d.get('timestamp')
    if not isinstance(m,dict) or not isinstance(m.get('content'),list): continue
    for b in m['content']:
        if not isinstance(b,dict): continue
        if b.get('type')=='tool_use' and b['name']=='AskUserQuestion': tu[b['id']]=(ts,b['input'])
        if b.get('type')=='tool_result' and b['tool_use_id'] in tu or (b.get('type')=='tool_result' and b['tool_use_id'] in tu): rs[b['tool_use_id']]=(ts,b.get('is_error'))
for i,(ts,inp) in sorted(tu.items(),key=lambda x:x[1][0] or ''):
    if (ts or '')>'2026-12-11T04:00': break
    r=rs.get(i)
    w=(p(r[0])-p(ts)).total_seconds()/60 if r and r[0] and ts else -1
    q=inp.get('questions',[{}])[0]
    print((ts or "?")[5:16],'wait %.0f'%w,'err' if r and r[1] else '',q.get('header',''),'|',q.get('question','')[:130].replace('\n',' '))
