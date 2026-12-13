import json,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
c=collections.Counter()
for x in open(O+'tools.jsonl'):
    r=json.loads(x)
    if r['sprint'] in (324,325,326) and r['kind']=='lead' and r['tool']=='ListAgents': c[(r['sprint'],r['step'])]+=1
for k,v in sorted(c.items()):
    if v>=10: print(k,v)
tot=collections.Counter()
for (s,st),v in c.items(): tot[s]+=v
print(dict(tot))
