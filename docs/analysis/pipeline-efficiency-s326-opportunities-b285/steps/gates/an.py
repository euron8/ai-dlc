import json,re
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
n=0;u=0;m=0
for l in open(O+'spawns.jsonl'):
    r=json.loads(l)
    if r['sprint']==326 and r['role']=='analyst' and re.search(r'lead[- ]rows?',r['description'],re.I):
        n+=1;u+=r['usd'];m+=r['minutes']; print(r['description'],round(r['usd'],2),r['minutes'])
print(n,round(u,2),round(m,1))
