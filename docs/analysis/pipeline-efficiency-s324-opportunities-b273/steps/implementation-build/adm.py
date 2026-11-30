import json,glob,re,collections,os,sys
from datetime import datetime,timezone
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
SPR=int(sys.argv[1]) if len(sys.argv)>1 else 324
meta={}
sess_set=set()
for l in open(O+'spawns.jsonl'):
    r=json.loads(l)
    if r['sprint']==SPR:
        meta[r['unit']]=r; sess_set.add(r['sess'])
def T(s): return datetime.strptime(s[:19],'%Y-%m-%dT%H:%M:%S').replace(tzinfo=timezone.utc)
refs=[]  # (ts, unit, role, desc, text)
adm=collections.Counter(); pred=collections.Counter(); ctrl=0
files=[]
for s in sess_set:
    for d in glob.glob(H+s+'*/subagents/agent-*.jsonl'): files.append((d,d.split('/')[-1][:-6]))
for d in glob.glob(H+'*.jsonl'):
    if d.split('/')[-1][:8] in {x[:8] for x in sess_set}: files.append((d,'LEAD'+d.split('/')[-1][:8]))
for f,u in files:
    for l in open(f):
        if 'admission:' not in l and 'NEVERPRESENT_x9q' not in l: continue
        try: r=json.loads(l)
        except: continue
        if r.get('type')!='user': continue
        c=r['message'].get('content')
        if not isinstance(c,list): continue
        for b in c:
            if b.get('type')!='tool_result': continue
            t=b.get('content'); t=' '.join(x.get('text','') for x in t if isinstance(x,dict)) if isinstance(t,list) else str(t)
            if 'NEVERPRESENT_x9q' in t: ctrl+=1
            if 'admission: ADMITTED' in t: adm[u]+=1
            if 'admission: REFUSED' in t:
                m=meta.get(u,{})
                pl=re.findall(r'predicate:[^\n]*',t)
                refs.append((r['timestamp'],u,m.get('role','lead' if u.startswith('LEAD') else '?'),(m.get('description') or '')[:40],pl[0][:110] if pl else t[:100].replace('\n',' ')))
refs.sort()
print('sprint',SPR,'files scanned',len(files),'REFUSED results',len(refs),'ADMITTED results',sum(adm.values()),'never-token control',ctrl)
# distinct (unit, predicate line)
dist=set((u,p) for _,u,_,_,p in refs); print('distinct (unit,predicate line)',len(dist),' units',len(set(u for _,u,*_ in refs)))
byd=collections.Counter(t[:10] for t,*_ in refs); print('by day',dict(sorted(byd.items())))
byr=collections.Counter(r for _,_,r,_,_ in refs); print('by role',dict(byr))
# per unit waits: first refused to next admitted? approximate: first and last refused ts
per=collections.defaultdict(list)
for t,u,r,d,p in refs: per[u].append(t)
tot=0
for u,ts in sorted(per.items(),key=lambda x:x[1][0]):
    m=meta.get(u,{})
    span=(T(ts[-1])-T(ts[0])).total_seconds()/60
    tot+=span
    print(ts[0][5:16],ts[-1][5:16],'n=%d'%len(ts),'span_min=%.0f'%span,m.get('role','?'),(m.get('description') or '')[:45],'life=%.0f'%m.get('minutes',0) if m else '')
print('sum first-to-last refused span (lower bound agent-min):',round(tot))
