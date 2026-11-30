import json,collections
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
rows=[json.loads(l) for l in open(O+'spawns.jsonl')]
print(len(rows)); print(json.dumps(rows[0])[:1200])
print(collections.Counter(r.get('role') for r in rows if r.get('sprint')==324).most_common(40))
