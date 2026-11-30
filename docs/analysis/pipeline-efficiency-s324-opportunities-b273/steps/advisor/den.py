#!/usr/bin/env python3 -I
import json, glob, collections, re
R = '/Users/n8/.claude/projects/-Users-n8-git-graph/'
D = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/advisor324/'
C = json.load(open(D + 'tagged.json'))
den = collections.Counter(); ex = {}
for sid in sorted({c['sess'] for c in C}):
    f = glob.glob(R + sid + '*.jsonl')[0]; uses = {}
    for l in open(f):
        try: r = json.loads(l)
        except Exception: continue
        m = r.get('message', {}); cc = m.get('content') if isinstance(m, dict) else None
        if not isinstance(cc, list): continue
        ts = r.get('timestamp') or ''
        if not ('2026-11-20T04:17:36' <= ts[:19] <= '2026-11-29T21:59:58'): continue
        for b in cc:
            if b.get('type') == 'tool_use': uses[b['id']] = (b['name'], json.dumps(b.get('input'))[:200])
            elif b.get('type') == 'tool_result' and b.get('is_error'):
                t = b.get('content'); t = '\n'.join(x.get('text', '') for x in t if isinstance(x, dict)) if isinstance(t, list) else str(t)
                if 'hook error' not in t[:120]: continue
                nm, inp = uses.get(b.get('tool_use_id'), ('?', ''))
                if 'touchpoint R is owed' in t: k = 'R-owed:' + nm
                elif 'ai-dlc-advisor-gate' in t and 'DENIED' in t:
                    k = 'gate:' + ('push/merge' if re.search(r'git push|gh pr merge|git merge', inp) else 'gate-ckpt' if 'gate-checkpoint' in inp else nm)
                else: continue
                den[k] += 1; ex.setdefault(k, t[:230].replace('\n', ' '))
for k, v in sorted(den.items()): print(v, k)
for k, v in ex.items(): print(k, '=>', v)
