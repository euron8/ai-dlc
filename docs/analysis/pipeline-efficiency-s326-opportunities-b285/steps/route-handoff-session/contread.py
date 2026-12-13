#!/usr/bin/env python3 -I
"""Reads of pipeline-continuation-log.md in lead sessions per sprint: Read tool calls, Bash calls naming it that are not git add/commit/mv (greps etc.), with the first 100 chars of each Bash. Control: Reads of pipeline-snapshot.md must be > 0."""
import json, collections
D = '/private/tmp/claude-501/s/585330788598/scratchpad/route-handoff-session.YLADA5/'
ses = [json.loads(l) for l in open(D + 'ev.jsonl')]
for sp in (324, 325, 326):
    rd = 0; bs = []; ctrl = 0
    for s in ses:
        if s['sprint'] != sp: continue
        for e in s['events']:
            if e[1] != 'tu': continue
            if e[2] == 'Read' and 'continuation-log' in e[3]: rd += 1
            if e[2] == 'Read' and 'pipeline-snapshot.md' in e[3]: ctrl += 1
            if e[2] == 'Bash' and 'continuation-log' in e[3] and 'git add' not in e[3] and 'git commit' not in e[3] and 'git mv' not in e[3]:
                bs.append((s['sess'][:8], e[3][:110].replace('\n', ' ')))
    print('s%d Read(contlog) %d | Bash naming it (not add/commit) %d | control Read(snapshot) %d' % (sp, rd, len(bs), ctrl))
    for b in bs[:8]: print('    ', b)
