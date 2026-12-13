import json,glob,os,sys
from datetime import datetime,timezone
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
def T(s): return datetime.strptime(s[:19],'%Y-%m-%dT%H:%M:%S').replace(tzinfo=timezone.utc).timestamp()
s=sys.argv[1]; lo=sys.argv[2]; hi=sys.argv[3]; thr=float(sys.argv[4])*60
f=glob.glob(H+s+'*.jsonl')[0]
ev=[]
for l in open(f):
    try: r=json.loads(l)
    except: continue
    ts=r.get('timestamp')
    if not ts or ts<lo or ts>hi: continue
    typ=r.get('type'); c=(r.get('message') or {}).get('content')
    kind=typ
    txt=''
    if typ=='user':
        if isinstance(c,str): kind='HUMAN?'; txt=c[:150]
        elif isinstance(c,list):
            if any(b.get('type')=='tool_result' for b in c): kind='tool_result'
            else:
                kind='HUMAN?'; txt=' '.join(b.get('text','') for b in c if b.get('type')=='text')[:150]
    elif typ=='assistant' and isinstance(c,list):
        tu=[b for b in c if b.get('type')=='tool_use']
        kind='asst-tool:'+(tu[0]['name']+':'+(tu[0]['input'].get('command','') or tu[0]['input'].get('description','') or '')[:70] if tu else '')
        if not tu: txt=' '.join(b.get('text','') for b in c if b.get('type')=='text')[:120]
    ev.append((ts,kind,txt.replace('\n',' ')))
ev.sort()
for a,b in zip(ev,ev[1:]):
    g=T(b[0])-T(a[0])
    if g>thr: print('%s -> %s gap %.0f min | before: %s %s | after: %s %s'%(a[0][5:19],b[0][11:19],g/60,a[1][:75],a[2][:60],b[1][:30],b[2][:110]))
