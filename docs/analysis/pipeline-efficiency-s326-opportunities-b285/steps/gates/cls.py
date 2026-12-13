import json,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
agg=collections.defaultdict(lambda:[0.0,0])
tc=collections.defaultdict(lambda:collections.Counter())
tl=collections.defaultdict(lambda:collections.defaultdict(float))
for l in open(O+'classes.jsonl'):
    r=json.loads(l)
    if r['sprint'] in (323,324,325,326) and r['step']=='gate-validation[implementation]':
        a=agg[(r['sprint'],r['cls'])]; a[0]+=r['active']/60; a[1]+=r['calls']
for k in sorted(agg): print(k,round(agg[k][0]),agg[k][1])
for l in open(O+'tools.jsonl'):
    r=json.loads(l)
    if r['sprint'] in (323,324,325,326) and r['step']=='gate-validation[implementation]' and r['kind']=='lead':
        tc[r['sprint']][r['tool']]+=1; tl[r['sprint']][r['tool']]+=r['lat']
for s in sorted(tc): print(s,{k:(v,round(tl[s][k]/60)) for k,v in tc[s].most_common(9)})
