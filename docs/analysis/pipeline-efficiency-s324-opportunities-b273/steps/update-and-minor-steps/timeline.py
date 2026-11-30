import json,sys,re
from datetime import datetime
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
import glob
f=glob.glob(P+sys.argv[1]+'*.jsonl')[0]
def p(x): return datetime.fromisoformat(x.replace('Z','+00:00'))
ev=[]
tu={}
for l in open(f):
    try: d=json.loads(l)
    except: continue
    ts=d.get('timestamp'); m=d.get('message')
    if not ts or not isinstance(m,dict): continue
    c=m.get('content')
    if isinstance(c,str):
        if d.get('type')=='user': ev.append((ts,'HUMAN',c[:100].replace('\n',' ')))
        continue
    if not isinstance(c,list): continue
    for b in c:
        if not isinstance(b,dict): continue
        t=b.get('type')
        if t=='tool_use':
            inp=b.get('input',{})
            s=inp.get('command') or inp.get('description') or inp.get('prompt') or json.dumps(inp)
            bg=' [BG]' if inp.get('run_in_background') else ''
            ev.append((ts,b['name']+bg,s[:int(sys.argv[2]) if len(sys.argv)>2 else 110].replace('\n',' ')))
        elif t=='text' and d.get('type')=='user':
            ev.append((ts,'HUMAN',b.get('text','')[:100].replace('\n',' ')))
prev=None
t0=p(ev[0][0])
for ts,n,s in ev:
    cur=p(ts)
    gap=(cur-prev).total_seconds()/60 if prev else 0
    prev=cur
    print('%6.1f +%5.1f %s %s'%((cur-t0).total_seconds()/60,gap,n,s))
