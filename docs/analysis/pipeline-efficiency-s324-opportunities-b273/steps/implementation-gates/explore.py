import json, collections, re
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
rows=[json.loads(l) for l in open(O+'spawns.jsonl')]
print(len(rows), rows[0].keys())
c=collections.Counter()
usd=collections.defaultdict(float)
for r in rows:
    if r['sprint'] in (321,322,323,324) and ('implementation' in r['step'] or 'gate' in r['step']):
        c[(r['sprint'],r['step'],r['role'])]+=1; usd[(r['sprint'],r['step'],r['role'])]+=r['usd'] or 0
for k in sorted(c): print(k,c[k],round(usd[k],1))
