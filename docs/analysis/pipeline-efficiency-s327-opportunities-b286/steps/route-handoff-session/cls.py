#!/usr/bin/env python3 -I
"""classes.jsonl (extractor) per sprint: active hours and calls of the lead classes that this step owns, lead kind only."""
import json, collections
R=[json.loads(l) for l in open('/private/tmp/claude-501/s/993211726063/scratchpad/out/classes.jsonl')]
C=collections.defaultdict(lambda:[0.0,0])
for r in R:
    if r['kind']!='lead' or r['sprint'] not in (324,325,326,327): continue
    C[(r['sprint'],r['cls'])][0]+=r['active']; C[(r['sprint'],r['cls'])][1]+=r['calls']
cl=sorted(set(c for _,c in C))
print('%-22s'%'class',*['s%d h/calls'%s for s in (324,325,326,327)])
for c in cl:
    print('%-22s'%c,*['%6.2f/%5d'%(C[(s,c)][0]/3600,C[(s,c)][1]) for s in (324,325,326,327)])
