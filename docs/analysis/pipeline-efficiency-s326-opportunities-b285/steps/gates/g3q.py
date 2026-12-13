import json,datetime as dt
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
T=lambda s: dt.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
for sp in (325,326):
    L=sorted([(T(r['start']),T(r['end']),r['description']) for r in map(json.loads,open(O+'spawns.jsonl')) if r['sprint']==sp and r['role']=='gate-adjudicator' and r['step'] in('implementation','gate-validation[implementation]')])
    print('s',sp,len(L),'g3 seats; sum seat min',round(sum(b-a for a,b,_ in L)/60))
    prev=None; gaps=[]
    for a,b,d in L:
        if prev is not None and a-prev<3600*3: gaps.append(round((a-prev)/60,1))
        prev=b
    print(' gaps seat-end->next seat-start (<3h):',gaps)
