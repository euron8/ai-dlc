import json
S = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/spawns.jsonl'
n = 0; usd = 0.0; mins = 0.0; allr = 0
for l in open(S):
    r = json.loads(l)
    if r['role'] == 'pre-reviewer':
        allr += 1
    if r['role'] == 'pre-reviewer' and r['sprint'] == 324:
        n += 1; usd += r['usd']; mins += r['minutes']
        print(r['start'], r['step'], r['model_ran'], r['model_bound'], r['effort_bound'], round(r['usd'], 2), r['minutes'], r['description'][:70])
print('s324 pre-reviewer spawns', n, 'usd', round(usd, 2), 'minutes', round(mins, 1), '| all-sprints pre-reviewer rows', allr)
