import json, collections
S = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/spawns.jsonl'
c = collections.Counter()
for l in open(S):
    r = json.loads(l)
    if r['sprint'] in (322, 323, 324) and r['step'] == 'implementation' and r['role'].endswith('escalated'):
        c[(r['sprint'], r['role'])] += 1
print(sorted(c.items()))
