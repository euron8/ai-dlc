"""SendMessage calls by sprint-324/323 leads (executed: paired with a non-error tool_result), recipient role/story from spawns.jsonl unit id,
idle = send time minus the recipient seat end (min). Prints per sprint: count by recipient role, and for dev-class recipients the idle list."""
import json,collections,sys,datetime as dt,statistics as st
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
T='/Users/n8/.claude/projects/-Users-n8-git-graph/'
P=lambda s: dt.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
sp_rows={}
for l in open(O+'spawns.jsonl'):
    r=json.loads(l); sp_rows[r['unit']]=r
for sp in (321,322,323,324):
    leads=[json.loads(l) for l in open(O+'units.jsonl')]
    leads=[u for u in leads if u['kind']=='lead' and u['sprint']==sp]
    cnt=collections.Counter(); idle=collections.defaultdict(list); tot=0; err=0; unk=0
    for u in leads:
        pend={}
        for l in open(T+u['unit']+'.jsonl',errors='replace'):
            try: r=json.loads(l)
            except: continue
            ts=r.get('timestamp') or ''
            c=(r.get('message') or {}).get('content')
            if not isinstance(c,list): continue
            for x in c:
                if x.get('type')=='tool_use' and x['name']=='SendMessage': pend[x['id']]=(ts,x['input'].get('to',''))
                if x.get('type')=='tool_result' and x.get('tool_use_id') in pend:
                    t0,to=pend.pop(x['tool_use_id'])
                    if x.get('is_error'): err+=1; continue
                    tot+=1
                    rr=sp_rows.get('agent-'+to) or sp_rows.get(to)
                    if not rr: unk+=1; cnt['(unresolved)']+=1; continue
                    cnt[rr['role']]+=1
                    if t0 and rr['end']: idle[rr['role']].append((P(t0)-P(rr['end']))/60)
    print('sprint',sp,'SendMessage executed',tot,'errored',err,'unresolved recipient',unk,dict(cnt.most_common(8)))
    for role in ('dev','dev-escalated','qa','code-reviewer','code-reviewer-escalated','gate-adjudicator','remediator'):
        v=idle.get(role,[])
        if v: print('   ',role,'n',len(v),'idle before message: median',round(st.median(v),1),'min p90',round(sorted(v)[int(0.9*(len(v)-1))],1),'max',round(max(v),1))
