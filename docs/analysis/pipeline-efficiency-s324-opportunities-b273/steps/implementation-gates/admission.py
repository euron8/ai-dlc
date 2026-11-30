"""Suite-admission waits in sprint 323/324 gate-and-build seats (qa, dev, dev-escalated, code-reviewer*, remediator in the implementation labels).
Per seat transcript: Bash tool_use whose command contains wait-for-deliverable or the admission call; latency = result ts - use ts; refusals = results containing 'refus' near 'admission|headroom'.
Prints per sprint/role: seats scanned, seats with a wait over 10 min, total wait minutes, refusal results, max single-seat wait."""
import json,collections,re,sys,datetime as dt
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
import glob,os
idx={os.path.basename(f)[:-6]:f for f in glob.glob('/Users/n8/.claude/projects/-Users-n8-git-graph/*/subagents/agent-*.jsonl')}
P=lambda s: dt.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
rows=[json.loads(l) for l in open(O+'spawns.jsonl')]
rows=[r for r in rows if r['sprint'] in (323,324) and r['step'] in ('implementation','gate-validation[implementation]') and r['role'] in ('qa','dev','dev-escalated','code-reviewer','code-reviewer-escalated','remediator')]
agg=collections.defaultdict(lambda:dict(seats=0,over10=0,wait=0.0,ref=0,maxw=0.0,miss=0,calls=0))
for r in rows:
    a=agg[(r['sprint'],r['role'])]; a['seats']+=1
    f=idx.get(r['unit'])
    if not f: a['miss']+=1; continue
    pend={}; w=0.0
    for l in open(f,errors='replace'):
        try: x=json.loads(l)
        except: continue
        ts=x.get('timestamp') or ''
        c=(x.get('message') or {}).get('content')
        if not isinstance(c,list): continue
        for b in c:
            if b.get('type')=='tool_use' and b['name']=='Bash':
                cmd=b['input'].get('command','')
                if re.search(r'wait-for-deliverable|suite-admission|record-run|admission',cmd) and ts: pend[b['id']]=ts
            if b.get('type')=='tool_result' and b.get('tool_use_id') in pend:
                t0=pend.pop(b['tool_use_id']); ct=b.get('content')
                if isinstance(ct,list): ct=' '.join(y.get('text','') for y in ct if isinstance(y,dict))
                ct=str(ct); a['calls']+=1
                if ts: w+=(P(ts)-P(t0))/60
                if re.search(r'refus',ct,re.I) and re.search(r'admission|headroom',ct,re.I): a['ref']+=1
    a['wait']+=w; a['maxw']=max(a['maxw'],w)
    if w>10: a['over10']+=1
print('sprint role seats missing-transcript calls over10min_seats wait_min refusals max_seat_wait_min')
for k in sorted(agg):
    a=agg[k]; print(k[0],k[1],a['seats'],a['miss'],a['calls'],a['over10'],round(a['wait']),a['ref'],round(a['maxw']))
