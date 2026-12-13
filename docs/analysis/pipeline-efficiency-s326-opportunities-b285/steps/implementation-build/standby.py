import json,glob,os
from datetime import datetime,timezone
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
def T(s): return datetime.strptime(s[:19],'%Y-%m-%dT%H:%M:%S').replace(tzinfo=timezone.utc).timestamp()
P={'opus':(4,.2,8,5),'sonnet':(2,.2,4,2.5)}
for SP in (324,325,326):
    tot={'n':0,'cc':0,'cr':0,'h1':0.0,'m5':0.0,'idle_min':0}
    seats=0; dollars=0.0
    for l in open(O+'spawns.jsonl'):
        r=json.loads(l)
        if r['sprint']!=SP or r['role'] not in('dev','dev-escalated') or not ('implementation' in r['step']): continue
        fs=glob.glob(H+'*/subagents/'+r['unit']+'.jsonl')
        if not fs: continue
        seats+=1; dollars+=r['usd']
        last=None; gapt=0
        for line in open(fs[0]):
            try: x=json.loads(line)
            except: continue
            ts=x.get('timestamp')
            if not ts: continue
            t=T(ts)
            if last is not None and t-last>300: gapt=t-last
            if x.get('type')=='assistant' and (x.get('message') or {}).get('usage'):
                u=x['message']['usage']; mdl='opus' if 'opus' in (x['message'].get('model') or '') else 'sonnet'
                if gapt:
                    cc=u.get('cache_creation_input_tokens',0) or 0
                    tot['n']+=1; tot['cc']+=cc; tot['cr']+=u.get('cache_read_input_tokens',0) or 0
                    tot['h1']+=cc*P[mdl][2]/1e6; tot['m5']+=cc*P[mdl][3]/1e6; tot['idle_min']+=gapt/60; gapt=0
            last=t
    print(SP,'dev seats',seats,'seat $ (1h)',round(dollars,1),{k:(round(v,1) if isinstance(v,float) else v) for k,v in tot.items()})
