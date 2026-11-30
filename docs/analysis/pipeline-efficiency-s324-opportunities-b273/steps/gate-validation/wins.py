import json,collections,sys
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
rows=[json.loads(l) for l in open(O+'segs.jsonl')]
print(len(rows)); print(rows[0].keys() if rows else '')
c=collections.Counter()
for r in rows:
    if r.get('kind')=='lead' and str(r.get('step','')).startswith('gate-validation['):
        c[(r['sprint'],r['step'])]+=1
for k in sorted(c): print(k,c[k])
ex=[r for r in rows if str(r.get('step','')).startswith('gate-validation[') and r['sprint']==324][:2]
for e in ex: print(json.dumps(e)[:900])
