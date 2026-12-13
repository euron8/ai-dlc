import json,glob,os,sys
from datetime import datetime,timezone
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
def T(s): return datetime.strptime(s[:19],'%Y-%m-%dT%H:%M:%S').replace(tzinfo=timezone.utc).timestamp()
want=sys.argv[1]
for l in open(O+'spawns.jsonl'):
    r=json.loads(l)
    if r['sprint']==325 and want in r['description'] and r['role'] in('dev','dev-escalated'):
        f=glob.glob(H+'*/subagents/'+r['unit']+'.jsonl')[0]
        prev=None
        print(r['description'],r['start'],r['end'])
        for line in open(f):
            x=json.loads(line); ts=x.get('timestamp')
            if not ts: continue
            t=T(ts)
            c=(x.get('message') or {}).get('content'); txt=''
            if x.get('type')=='user':
                if isinstance(c,str): txt='USER '+c[:200]
                elif isinstance(c,list):
                    tt=[b for b in c if b.get('type')=='text']
                    if tt: txt='USER '+tt[0]['text'][:300]
            elif x.get('type')=='assistant' and isinstance(c,list):
                tt=[b for b in c if b.get('type')=='text']
                if tt: txt='ASST '+tt[0]['text'][:200]
            if prev and t-prev>240 or txt.startswith('USER'):
                print(ts[11:19],'gap=%.0fmin'%((t-(prev or t))/60),txt.replace('\n',' ')[:320])
            prev=t
