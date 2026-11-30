"""Executed gate-transition.sh calls in lead transcripts of sprints 323 and 324: pairs Bash tool_use with tool_result; command must start (after cd/;) with a direct
`gate-transition.sh <story> <gate>` call (not a heredoc or loop). Reports per gate: calls, latency (tool_use ts to result ts), exits refused (result has REFUSED or a non-zero marker),
and REFUSED classes."""
import json,re,collections,sys,datetime as dt,statistics as st
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
T='/Users/n8/.claude/projects/-Users-n8-git-graph/'
P=lambda s: dt.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
for sp in (323,324):
    leads=[u for u in map(json.loads,open(O+'units.jsonl')) if u['kind']=='lead' and u['sprint']==sp]
    per=collections.defaultdict(list); refused=collections.Counter(); cls=collections.Counter(); err=collections.Counter(); n=0
    for u in leads:
        pend={}
        for l in open(T+u['unit']+'.jsonl',errors='replace'):
            try: r=json.loads(l)
            except: continue
            ts=r.get('timestamp') or ''
            c=(r.get('message') or {}).get('content')
            if not isinstance(c,list): continue
            for x in c:
                if x.get('type')=='tool_use' and x['name']=='Bash':
                    cmd=x['input'].get('command','')
                    m=re.search(r'gate-transition\.sh\s+(\d+-\d+|\d+)\s+(1|2|3|close)\b',cmd)
                    if m and ts: pend[x['id']]=(ts,m.group(2),cmd)
                if x.get('type')=='tool_result' and x.get('tool_use_id') in pend:
                    t0,g,cmd=pend.pop(x['tool_use_id'])
                    ct=x.get('content')
                    if isinstance(ct,list): ct=' '.join(y.get('text','') for y in ct if isinstance(y,dict))
                    ct=str(ct); lat=P(ts)-P(t0) if ts else None
                    n+=1
                    per[g].append(lat)
                    if 'REFUSED' in ct or x.get('is_error'):
                        refused[g]+=1
                        for k in re.findall(r'REFUSED[^\n]{0,4}?\b([a-z][a-z0-9-]{3,30})',ct): cls[k]+=1
    print('s',sp,'calls',n)
    for g in ('1','2','3','close'):
        v=[x for x in per[g] if x is not None]
        if v: print('  gate',g,'n',len(v),'refused/errored',refused[g],'latency s: mean',round(sum(v)/len(v),1),'median',round(st.median(v),1),'max',round(max(v),1),'sum min',round(sum(v)/60,1))
    print('  REFUSED classes',dict(cls.most_common(10)))
