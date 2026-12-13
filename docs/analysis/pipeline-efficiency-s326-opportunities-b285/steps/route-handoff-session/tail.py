#!/usr/bin/env python3 -I
"""Dump the closing events of a session from a UTC time: tail.py <sess8> <ISO start> [maxarg]. Input ev.jsonl."""
import json, sys
from datetime import datetime
D = '/private/tmp/claude-501/s/585330788598/scratchpad/route-handoff-session.YLADA5/'
T = lambda s: datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
sid, t0 = sys.argv[1], T(sys.argv[2]); w = int(sys.argv[3]) if len(sys.argv) > 3 else 160
for s in map(json.loads, open(D + 'ev.jsonl')):
    if not s['sess'].startswith(sid): continue
    prev = None
    for e in s['events']:
        if e[0] < t0: continue
        end = e[6] if (e[1] == 'tu' and len(e) > 6) else e[0]
        gap = (e[0] - prev) if prev else 0
        print(datetime.utcfromtimestamp(e[0]).strftime('%H:%M:%S'), 'gap%4d' % gap, 'run%4d' % (end - e[0]), e[1], e[2][:22], e[3][:w].replace('\n', ' '), 'rb=%d' % e[4])
        prev = end
