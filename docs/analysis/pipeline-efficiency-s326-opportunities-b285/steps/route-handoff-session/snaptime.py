#!/usr/bin/env python3 -I
"""snapshot-update.sh Bash calls per sprint, pipeline sessions (skills has ai-dlc): count, tool run minutes (call->result), gap+run minutes
(previous event end -> result, gaps over 600 s dropped), by kind. Also continuation-log writes (git add of pipeline-continuation-log.md) and
calls whose command is snapshot-update.sh piped through tail/cut. Input ev.jsonl."""
import json, re, collections, statistics as S
D = '/private/tmp/claude-501/s/585330788598/scratchpad/route-handoff-session.YLADA5/'
ses = [json.loads(l) for l in open(D + 'ev.jsonl')]
def kind(a):
    k = []
    for op in ('--move-to-history', '--row-delete', '--row-status', '--row-replace', '--row-add', '--activity', '--open-item', '--set', '--key-delete', '--check', '--help'):
        if op in a: k.append(op)
    return '+'.join(k[:2]) or 'other'
out = {}
for sp in (324, 325, 326):
    runs = []; gr = []; byk = collections.defaultdict(lambda: [0, 0.0, 0.0]); cl = 0; clrun = []; err = 0
    for s in ses:
        if s['sprint'] != sp or 'ai-dlc' not in s['skills']: continue
        ev = s['events']; prev = None
        for e in ev:
            end = e[6] if (e[1] == 'tu' and len(e) > 6) else e[0]
            if e[1] == 'tu' and e[2] == 'Bash' and 'snapshot-update' in e[3] and 'git ' not in e[3][:20]:
                run = end - e[0]; gap = e[0] - prev if prev else 0
                if gap > 600: gap = 0
                runs.append(run); gr.append(gap + run)
                kk = kind(e[3]); byk[kk][0] += 1; byk[kk][1] += run; byk[kk][2] += gap + run
                if e[5]: err += 1
            if e[1] == 'tu' and e[2] == 'Bash' and 'pipeline-continuation-log' in e[3]:
                cl += 1; clrun.append(end - e[0])
            prev = end
    print('s%d snapshot-update calls %d (is_error %d) tool-run min %.1f median %.1fs p90 %.1fs max %.0fs | gap+run min %.1f | continuation-log Bash calls %d' % (
        sp, len(runs), err, sum(runs) / 60, S.median(runs), sorted(runs)[int(len(runs) * .9)], max(runs), sum(gr) / 60, cl))
    for k, v in sorted(byk.items(), key=lambda x: -x[1][2])[:7]:
        print('    %-32s n %4d run %.1f min  gap+run %.1f min' % (k, v[0], v[1] / 60, v[2] / 60))
