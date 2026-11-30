#!/usr/bin/env python3 -I
"""Snapshot-update call composition and what precedes a move-to-history call (s323, s324 pipeline sessions; raw transcripts).
For each Bash call containing snapshot-update.sh: op set, own result (budget refusal / any refusal / error), and whether the PREVIOUS snapshot-update call
in the same session returned 'REFUSED by the budget' or a 'trim soon' warn line. Output: counts."""
import json, re, collections
D = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-route.LoGyrc/'
R = '/Users/n8/.claude/projects/-Users-n8-git-graph/'
ses = [json.loads(l) for l in open(D + 'ev.jsonl')]
OPS = re.compile(r'--(row-add|row-delete|row-status|row-set|row-replace|activity|set|line-add|line-replace|line-delete|open-item|open-item-file|move-to-history|section-add)\b')
for sp in (323, 324):
    cat = collections.Counter(); prevflag = collections.Counter(); n = 0
    for s in ses:
        if s['sprint'] != sp or 'ai-dlc' not in s['skills']: continue
        pend = {}; last = None
        for l in open(R + s['sess'] + '.jsonl'):
            if 'snapshot-update' not in l and not pend: continue
            try: r = json.loads(l)
            except Exception: continue
            if not r.get('timestamp'): continue
            m = r.get('message', {}); c = m.get('content') if isinstance(m, dict) else None
            if not isinstance(c, list): continue
            for b in c:
                if b.get('type') == 'tool_use' and b['name'] == 'Bash' and 'snapshot-update.sh' in b['input'].get('command', ''):
                    ops = set(OPS.findall(b['input']['command']))
                    pend[b['id']] = (ops, last)
                elif b.get('type') == 'tool_result' and b.get('tool_use_id') in pend:
                    ops, pl = pend.pop(b['tool_use_id'])
                    cc = b.get('content'); t = cc if isinstance(cc, str) else ' '.join(x.get('text', '') for x in cc if isinstance(x, dict))
                    own = 'budget-refused' if 'REFUSED by the budget' in t else ('warn-trim-soon' if 'trim soon' in t else ('other-refused' if 'REFUSED' in t or 'refused' in t else 'ok'))
                    n += 1
                    if 'move-to-history' in ops:
                        k = 'move-only' if ops == {'move-to-history'} else 'move+other'
                        cat[k] += 1; cat[k + ':own=' + own] += 1
                        prevflag[k + ':prev=' + (pl or 'none')] += 1
                    last = own
    print('s%d snapshot-update calls %d' % (sp, n), dict(sorted(cat.items())))
    print('   previous call result before move calls', dict(sorted(prevflag.items())))
