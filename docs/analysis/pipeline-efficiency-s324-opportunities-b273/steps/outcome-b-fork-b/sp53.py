import json
S = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/spawns.jsonl'
tot = {}
for l in open(S):
    r = json.loads(l)
    if r.get('sprint') != 324 or r.get('step') != 'implementation':
        continue
    if r['role'] not in ('code-reviewer', 'qa', 'code-reviewer-escalated'):
        continue
    d = r.get('description', '')
    if '5-3' in d or '5.3' in d:
        print(r['start'], r['role'], round(r['usd'], 2), r['minutes'], d[:60])
        k = r['role']
        t = tot.setdefault(k, [0, 0.0, 0.0]); t[0] += 1; t[1] += r['usd']; t[2] += r['minutes']
print(tot)
