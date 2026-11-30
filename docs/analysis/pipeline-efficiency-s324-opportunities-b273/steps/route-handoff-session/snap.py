#!/usr/bin/env python3 -I
"""snapshot-update.sh calls by kind per sprint (executed = has a tool_result and not is_error), plus budget/conservation/trim calls, from ev.jsonl.
Population: pipeline sessions (skills has ai-dlc) and all lead sessions labelled in the sprint. Note arg is the first 300 chars of the command."""
import json, re, collections
D = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-route.LoGyrc/'
ses = [json.loads(l) for l in open(D + 'ev.jsonl')]
def kind(cmd):
    if re.search(r'snapshot-update\.sh[^|;&]*--help', cmd): return 'help'
    if '--move-to-history' in cmd or '--trim' in cmd: return 'trim'
    if re.search(r'--row-(delete|status|set|replace|add)', cmd): return 'row'
    if '--activity' in cmd: return 'activity'
    if re.search(r'--(set|line|line-add|line-replace|open-item|open-item-file|section|section-add|decision)', cmd): return 'set/line/open'
    return 'other'
for pop in ('pipeline', 'all'):
    print('== population', pop)
    for sp in (321, 322, 323, 324):
        cat = collections.Counter(); err = 0; extra = collections.Counter(); consec = 0
        for s in ses:
            if s['sprint'] != sp: continue
            if pop == 'pipeline' and 'ai-dlc' not in s['skills']: continue
            prev = None
            for e in s['events']:
                if e[1] != 'tu': continue
                if e[2] == 'Bash':
                    c = e[3]
                    if 'snapshot-update.sh' in c:
                        if e[5]: err += 1
                        cat[kind(c)] += 1
                        if prev: consec += 1
                        prev = 1; continue
                    if 'validate-artifact-budget' in c: extra['budget-gate'] += 1
                    if 'validate-snapshot-conservation' in c: extra['conservation'] += 1
                    if re.search(r'trim-snapshot|repair-conservation', c): extra['handwritten-trim'] += 1
                    if 'resume-preflight' in c: extra['resume-preflight'] += 1
                    if 'check-owed-derivations' in c: extra['check-owed'] += 1
                prev = None
        print(sp, dict(cat), 'total', sum(cat.values()), 'is_error', err, 'consecutive', consec, dict(extra))
