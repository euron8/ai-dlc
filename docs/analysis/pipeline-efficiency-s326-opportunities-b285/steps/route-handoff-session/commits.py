#!/usr/bin/env python3 -I
"""Lead Bash calls that run `git commit` in pipeline sessions, per sprint, classed by what they stage/say:
 contlog (mentions pipeline-continuation-log), snapshot (mentions pipeline-snapshot, not contlog), handoff (handoff-run.sh commit), other.
Count, tool run min, gap+run min (gap capped 600 s). Also the calls whose only job is committing the continuation log (command starts git add ... continuation-log)."""
import json, re, collections
D = '/private/tmp/claude-501/s/585330788598/scratchpad/route-handoff-session.YLADA5/'
ses = [json.loads(l) for l in open(D + 'ev.jsonl')]
for sp in (324, 325, 326):
    C = collections.defaultdict(lambda: [0, 0.0, 0.0]); only = [0, 0.0]
    for s in ses:
        if s['sprint'] != sp or 'ai-dlc' not in s['skills']: continue
        prev = None
        for e in s['events']:
            end = e[6] if (e[1] == 'tu' and len(e) > 6) else e[0]
            if e[1] == 'tu' and e[2] == 'Bash':
                a = e[3]
                k = None
                if 'handoff-run.sh commit' in a: k = 'handoff-run commit'
                elif 'git commit' in a:
                    if 'continuation-log' in a: k = 'contlog'
                    elif 'pipeline-snapshot' in a or 'snapshot' in a: k = 'snapshot'
                    else: k = 'other'
                if k:
                    gap = (e[0] - prev) if prev else 0
                    if gap > 600: gap = 0
                    C[k][0] += 1; C[k][1] += end - e[0]; C[k][2] += gap + end - e[0]
                    if k == 'contlog' and re.match(r'\s*git add [^&;]*continuation-log[^&;]*&&\s*git commit', a):
                        only[0] += 1; only[1] += gap + end - e[0]
            prev = end
    print('s%d' % sp, {k: (v[0], round(v[1] / 60, 1), round(v[2] / 60, 1)) for k, v in C.items()}, '(n, run min, gap+run min); pure contlog-only commit calls %d = %.1f min' % (only[0], only[1] / 60))
