#!/usr/bin/env python3 -I
import json
from datetime import datetime, timezone
D='/private/tmp/claude-501/s/585330788598/scratchpad/route-handoff-session.YLADA5/'
for s in map(json.loads,open(D+'ev.jsonl')):
    if not s['sess'].startswith('e0e421e9'): continue
    ev=s['events']
    for i,e in enumerate(ev):
        if e[1]=='tu' and e[2]=='Bash' and 'snapshot-update' in e[3] and len(e)>6 and e[6]-e[0]>250:
            print(datetime.fromtimestamp(e[0],timezone.utc).strftime('%m-%d %H:%M:%S'),round(e[6]-e[0]),'err',e[5],e[3][:300].replace('\n',' '))
            for k in range(max(0,i-2),min(len(ev),i+3)):
                x=ev[k]; print('     ',k-i,x[1],x[2][:20],str(x[3])[:100].replace('\n',' '))
