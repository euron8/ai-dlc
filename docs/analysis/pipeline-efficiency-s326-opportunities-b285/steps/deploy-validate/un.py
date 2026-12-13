import json,datetime
def P(t): return datetime.datetime.strptime(t[:19],"%Y-%m-%dT%H:%M:%S")
for sp,t0,t1 in ((324,'2026-11-29T13:38:01','2026-11-29T18:38:46'),(325,'2026-12-06T11:28:04','2026-12-07T22:30'),(326,'2026-12-12T13:42:22','2026-12-12T17:43')):
    iv=[]
    for l in open('spawns.jsonl'):
        d=json.loads(l)
        if d['sprint']==sp and d['step']=='deploy-validate': iv.append((P(d['start']),P(d['end'])))
    iv.sort();tot=0;cur=None
    for a,b in iv:
        if cur and a<=cur[1]: cur=(cur[0],max(cur[1],b))
        else:
            if cur: tot+=(cur[1]-cur[0]).total_seconds()
            cur=(a,b)
    tot+=(cur[1]-cur[0]).total_seconds()
    print(sp,'union seat minutes',round(tot/60,1),'sum',round(sum((b-a).total_seconds() for a,b in iv)/60,1),'n',len(iv))
