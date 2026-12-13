#!/usr/bin/env python3 -I
"""What preceded each handoff.md Read: nearest preceding human/stop-hook text (first 90 chars) and its distance in calls; and the fraction of handoffs that follow a human 'handoff' request."""
import json, re
D='/private/tmp/claude-501/s/585330788598/scratchpad/route-handoff-session.YLADA5/'
for s in map(json.loads,open(D+'ev.jsonl')):
    if s['sprint'] not in (325,326) or 'ai-dlc' not in s['skills']: continue
    ev=s['events']; last=None
    hs=[i for i,e in enumerate(ev) if e[1]=='tu' and e[2]=='Read' and 'steps/handoff.md' in e[3]]
    done=-100
    for i in hs:
        if i-done<60: continue
        done=i
        pre=[(k,e) for k,e in enumerate(ev[max(0,i-30):i]) if e[1] in ('hu','sh')]
        # look for 'handoff' mention
        txt=[e[3][:90].replace('\n',' ') for k,e in pre][-2:]
        print(s['sprint'],s['sess'][:8],'handoff read at event',i,'| preceding human/hook:',txt)
