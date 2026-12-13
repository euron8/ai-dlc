#!/usr/bin/env python3 -I
"""Sprint-close sequence of the last lead session of s325 (686d3690) and s326 (822ff83c): window = first `retro-close.sh merge` Bash call -> last `pipeline-paused.flag` touch.
Counts: calls, Stop-hook fires, advisor, git commit calls, calls naming kill/ps (stalled-process handling), wall minutes; and the phase split at `retro-close.sh finish`."""
import json, collections
D='/private/tmp/claude-501/s/585330788598/scratchpad/route-handoff-session.YLADA5/'
for sid in ('686d3690','822ff83c'):
    for s in map(json.loads,open(D+'ev.jsonl')):
        if not s['sess'].startswith(sid): continue
        ev=s['events']
        i0=next(i for i,e in enumerate(ev) if e[1]=='tu' and e[2]=='Bash' and 'retro-close.sh merge' in e[3])
        i1=max(i for i,e in enumerate(ev) if e[1]=='tu' and e[2]=='Bash' and 'touch _bmad-output/pipeline-paused.flag' in e[3])
        fin=next(i for i,e in enumerate(ev) if i>=i0 and e[1]=='tu' and e[2]=='Bash' and 'retro-close.sh finish' in e[3])
        def cnt(a,b):
            c=collections.Counter()
            for e in ev[a:b+1]:
                if e[1]=='sh': c['stop_hook']+=1
                if e[1]!='tu': continue
                c['calls']+=1
                if e[2]=='advisor' or e[2].startswith('mcp__advisor'): c['advisor']+=1
                if e[2]=='Bash':
                    if 'git commit' in e[3]: c['git_commit']+=1
                    if 'kill' in e[3] or e[3].startswith('ps ') or 'ps -' in e[3][:20]: c['kill_ps']+=1
                    if 'git push' in e[3]: c['push']+=1
                if e[2] in ('Read',) : c['read']+=1
            return dict(c)
        print(sid,'merge->pause flag: %.1f min'%((ev[i1][0]-ev[i0][0])/60),cnt(i0,i1))
        print('   merge..before finish: %.1f min'%((ev[fin][0]-ev[i0][0])/60),cnt(i0,fin-1),'| finish..pause flag: %.1f min'%((ev[i1][0]-ev[fin][0])/60),cnt(fin,i1))
