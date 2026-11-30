import json, sys, collections, datetime as dt
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
sp=int(sys.argv[1]); steps=sys.argv[2].split(','); gap=float(sys.argv[3])
def T(s): return dt.datetime.strptime(s[:19],'%Y-%m-%dT%H:%M:%S')
rows=[]
for l in open(O+'spawns.jsonl'):
    d=json.loads(l)
    if d.get('sprint')==sp and d.get('step') in steps and 'role' in d: rows.append(d)
rows.sort(key=lambda d:d['start'])
cl=[]; cur=None
for d in rows:
    s,e=T(d['start']),T(d['end'])
    if cur and (s-cur['end']).total_seconds()<=gap:
        cur['rows'].append(d); cur['end']=max(cur['end'],e)
    else:
        cur={'start':s,'end':e,'rows':[d]}; cl.append(cur)
tot=0
for c in cl:
    r=c['rows']; roles=collections.Counter(x['role'][:5] for x in r)
    usd=sum(x['usd'] for x in r); tot+=usd
    # tail: time from the second-latest end to the last end
    ends=sorted(T(x['end']) for x in r)
    tail=(ends[-1]-ends[-2]).total_seconds()/60 if len(ends)>1 else 0
    # median end
    med=(ends[len(ends)//2]-c['start']).total_seconds()/60
    print(c['start'].strftime('%m-%d %H:%M'),c['end'].strftime('%H:%M'),'wall %6.1f'%((c['end']-c['start']).total_seconds()/60),'n=%3d'%len(r),'$%7.2f'%usd,'medend %5.1f tail %5.1f'%(med,tail),dict(roles),'|',r[0]['description'][:40])
print('total',round(tot,1),len(rows))
