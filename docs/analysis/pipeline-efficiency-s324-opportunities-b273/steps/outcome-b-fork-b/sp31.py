import json, collections
S = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/spawns.jsonl'
roles = collections.defaultdict(lambda: [0, 0.0, 0.0])
rows = []
for l in open(S):
    r = json.loads(l)
    if r.get('sprint') != 324 or r.get('step') != 'implementation':
        continue
    rr = roles[r['role']]
    rr[0] += 1; rr[1] += r['usd']; rr[2] += r['minutes']
    d = r.get('description', '')
    if '3-1' in d or '3.1' in d or 'story 3-1' in d.lower():
        rows.append((r['start'], r['role'], r['model_ran'], round(r['usd'], 2), r['minutes'], d[:70]))
for k, v in sorted(roles.items()):
    print(k, v[0], round(v[1], 2), round(v[2], 1))
print('--- story 3-1 spawns')
for x in sorted(rows):
    print(x)
