import json,collections,sys
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
step=sys.argv[1]; sp=int(sys.argv[2])
c=collections.Counter(); l=collections.defaultdict(float)
for x in open(O+'tools.jsonl'):
    r=json.loads(x)
    if r['sprint']==sp and r['step']==step and r['kind']=='lead': c[r['tool']]+=1; l[r['tool']]+=r['lat']
print(sp,step,{k:(v,round(l[k]/60,1)) for k,v in c.most_common(10)})
