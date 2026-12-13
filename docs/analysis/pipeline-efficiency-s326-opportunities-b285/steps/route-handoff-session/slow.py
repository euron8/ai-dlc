#!/usr/bin/env python3 -I
"""snapshot-update.sh Bash calls with tool run >10 s per sprint (pipeline sessions): count, minutes, and the command heads of the 5 slowest. Control: total calls > 0."""
import json
D='/private/tmp/claude-501/s/585330788598/scratchpad/route-handoff-session.YLADA5/'
ses=[json.loads(l) for l in open(D+'ev.jsonl')]
for sp in (324,325,326):
    r=[]
    for s in ses:
        if s['sprint']!=sp or 'ai-dlc' not in s['skills']: continue
        for e in s['events']:
            if e[1]=='tu' and e[2]=='Bash' and 'snapshot-update' in e[3] and len(e)>6: r.append((e[6]-e[0],e[3][:90].replace('\n',' '),s['sess'][:6]))
    sl=[x for x in r if x[0]>10]
    print('s%d total %d, >10s: %d, minutes %.1f of %.1f'%(sp,len(r),len(sl),sum(x[0] for x in sl)/60,sum(x[0] for x in r)/60))
    for x in sorted(sl,reverse=True)[:4]: print('   ',round(x[0]),x[2],x[1])
