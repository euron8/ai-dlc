import json, collections, sys
S = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/'
for d in ('out.efQCR6', 'outoff.yzxEqK', 'out0.wNKpUF'):
    units = {}; bucket = {}
    for l in open(S + d + '/units.jsonl'):
        u = json.loads(l); units[u['unit']] = u
        if u['kind'] == 'lead':
            bucket[u['sess'][:8]] = 'pipeline' if any(k.split('|', 1)[0] != 'pre-step' for k in u['tok']) else ('ai-dlc-update' if u['skills'].get('ai-dlc-update') else 'other')
    c = collections.Counter(); st = collections.Counter()
    for l in open(S + d + '/spawns.jsonl'):
        s = json.loads(l)
        if s['sprint'] not in (323, 324): continue
        c[(s['sprint'], bucket.get(s['sess'], '?'))] += 1
        if bucket.get(s['sess']) != 'pipeline': st[(s['sprint'], bucket.get(s['sess'], '?'), s['step'])] += 1
    print(d, dict(c)); print('  non-pipeline owners:', dict(st))
