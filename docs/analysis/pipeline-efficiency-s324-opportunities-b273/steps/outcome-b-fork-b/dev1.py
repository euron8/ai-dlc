import json
S = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/spawns.jsonl'
rs = [json.loads(l) for l in open(S)]
d = sorted((r['start'], r['role']) for r in rs if r['sprint'] == 324 and r['role'].startswith('dev') and r['step'] == 'implementation')
print(d[0], len(d))
p = sorted(r['start'] for r in rs if r['sprint'] == 324 and r['role'] == 'pre-reviewer')
print(p[0])
