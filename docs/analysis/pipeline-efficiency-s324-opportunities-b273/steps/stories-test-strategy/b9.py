import json, statistics as st, datetime as dt
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
def T(s): return dt.datetime.strptime(s[:19],'%Y-%m-%dT%H:%M:%S')
W={323:('2026-11-18T03:55','2026-11-18T04:30'),324:('2026-11-24T02:43','2026-11-24T03:05')}
for sp,(a,b) in W.items():
    r=[]
    for l in open(O+'spawns.jsonl'):
        d=json.loads(l)
        if d.get('sprint')==sp and d.get('role') in ('sm','dev','architect','tea') and a<=d['start']<=b: r.append(d)
    f=min(T(d['start']) for d in r); e=max(T(d['end']) for d in r)
    print(sp,'seats',len(r),'first',f.time(),'last end',e.time(),'wall %.1f min'%((e-f).total_seconds()/60),'usd %.2f'%sum(d['usd'] for d in r))
    for role in ('sm','dev','architect','tea'):
        x=[d for d in r if d['role']==role]
        md=[d['minutes'] for d in x]
        print('   ',role,len(x),'median min %.1f'%st.median(md),'max %.1f'%max(md),'usd %.2f'%sum(d['usd'] for d in x))
