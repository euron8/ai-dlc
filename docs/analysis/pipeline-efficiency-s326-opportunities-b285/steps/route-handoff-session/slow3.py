#!/usr/bin/env python3 -I
"""Of the snapshot-update.sh Bash calls with tool run >10 s: how many also run git commit/push/validators (compound) vs a bare snapshot-update call; minutes each. Control: bare calls <=10 s exist."""
import json
D='/private/tmp/claude-501/s/585330788598/scratchpad/route-handoff-session.YLADA5/'
ses=[json.loads(l) for l in open(D+'ev.jsonl')]
for sp in (324,325,326):
    b=[0,0.0]; c=[0,0.0]; fast=0
    for s in ses:
        if s['sprint']!=sp or 'ai-dlc' not in s['skills']: continue
        for e in s['events']:
            if e[1]=='tu' and e[2]=='Bash' and 'snapshot-update' in e[3] and len(e)>6:
                d=e[6]-e[0]
                comp=any(k in e[3] for k in ('git commit','git push','validate-','verdict.sh','git add','gate-run','render-brief'))
                if d>10:
                    t=c if comp else b; t[0]+=1; t[1]+=d/60
                elif not comp: fast+=1
    print('s%d >10s: bare %d calls %.1f min | compound %d calls %.1f min | bare calls <=10s %d'%(sp,b[0],b[1],c[0],c[1],fast))
