import json, sys
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
pat=sys.argv[1].lower(); sp=int(sys.argv[2])
for l in open(O+'spawns.jsonl'):
    d=json.loads(l)
    if d.get('sprint')==sp and pat in (d.get('description') or '').lower():
        print(d['unit'],d['sess'],d['start'],d['end'],d['description'])
        print((d.get('final_text') or '')[:int(sys.argv[3])])
        print('----')
