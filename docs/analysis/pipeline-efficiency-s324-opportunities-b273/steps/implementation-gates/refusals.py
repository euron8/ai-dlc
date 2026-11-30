"""Dispatch-guard refusals of Agent calls in sprint-324 lead transcripts (executed calls only: pairs each Agent tool_use with its tool_result by id; counts results whose text contains 'dispatch guard: refused').
Prints per role: refusals; reason heads; and for each refusal the delay to the next successful Agent launch with the same description."""
import json,collections,re,sys,datetime as dt
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
T='/Users/n8/.claude/projects/-Users-n8-git-graph/'
sp=int(sys.argv[1]) if len(sys.argv)>1 else 324
leads=[json.loads(l) for l in open(O+'units.jsonl')]
leads=[u for u in leads if u['kind']=='lead' and u['sprint']==sp]
P=lambda s: dt.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
calls=[]
total=0
for u in leads:
    pend={}
    for l in open(T+u['unit']+'.jsonl',errors='replace'):
        try: r=json.loads(l)
        except: continue
        ts=r.get('timestamp') or ''
        c=(r.get('message') or {}).get('content')
        if not isinstance(c,list): continue
        for x in c:
            if x.get('type')=='tool_use' and x['name']=='Agent':
                pend[x['id']]=(ts,x['input'].get('subagent_type',''),x['input'].get('description',''))
            if x.get('type')=='tool_result' and x.get('tool_use_id') in pend:
                t0,role,d=pend.pop(x['tool_use_id'])
                ct=x.get('content')
                if isinstance(ct,list): ct=' '.join(y.get('text','') for y in ct if isinstance(y,dict))
                ct=str(ct); total+=1
                kind='refused' if 'dispatch guard: refused' in ct else ('launched' if 'launched successfully' in ct else 'other')
                if t0: calls.append((t0,ts,role,d,kind,ct))
print('sprint',sp,'Agent calls paired',total,'control: token that no result carries ->',sum(1 for c in calls if 'ZZNOPE-QX' in c[5]),'(must be 0); launched >0:',sum(1 for c in calls if c[4]=='launched'))
ref=[c for c in calls if c[4]=='refused']
print('refused',len(ref))
byrole=collections.Counter(c[2] for c in ref); print('by role',dict(byrole))
heads=collections.Counter()
for c in ref:
    m=re.search(r'because (.{0,70})',c[5]); heads[(c[2],(m.group(1) if m else c[5][:70]))]+=1
for k,v in heads.most_common(14): print(v,k)
# delay to next launch of same role+story-ish description
launched=[c for c in calls if c[4]=='launched']
delays=[]
for c in ref:
    sk=re.findall(r'\d[.-]\d',c[3])
    nxt=[l for l in launched if l[2]==c[2] and P(l[0])>P(c[0]) and (not sk or any(s.replace('.','-') in l[3].replace('.','-') for s in sk))]
    if nxt:
        l=min(nxt,key=lambda l:P(l[0])); delays.append((c[2],c[0][5:16],(P(l[0])-P(c[0]))/60,c[3][:50]))
print('refusals with a later same-role launch',len(delays))
gate=[d for d in delays if d[0] in ('code-reviewer','code-reviewer-escalated','qa','gate-adjudicator','pre-reviewer')]
for d in sorted(gate,key=lambda d:d[1]): print(d[0],d[1],round(d[2],1),'min',d[3])
print('gate-role delay sum min',round(sum(d[2] for d in gate),1),'median',round(sorted(d[2] for d in gate)[len(gate)//2],1) if gate else None)

seen=set()
for c in ref:
    if c[2] in ('qa','code-reviewer','code-reviewer-escalated','gate-adjudicator'):
        m=re.search(r'refused a .{0,400}',c[5]); k=re.sub(r'\d-\d','N-M',m.group(0)[:260]) if m else c[5][:200]
        k=re.sub(r's324/gate-transition/[^ ]+','PLAN',k)
        if k in seen: continue
        seen.add(k); print('FULL:',c[2],c[0][5:16],c[5][:900].replace('\n',' ')); print()
