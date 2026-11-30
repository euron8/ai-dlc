import json
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
r=sorted([json.loads(l) for l in open(O+'spawns.jsonl')],key=lambda x:x['start'])
for x in r:
    if x['sprint']==323 and x['step']=='architecture' and x['role'] in('remediator','adversary','general-purpose'):
        print(x['start'][5:16],x['end'][11:16],x['role'][:5],round(x['minutes'],1),x['description'][:44])
