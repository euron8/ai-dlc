#!/usr/bin/env python3 -I
"""Print assistant text blocks of a lead transcript between two UTC times: said.py <sess prefix> <t0> <t1> [maxchars]."""
import json, sys, glob
D = '/Users/n8/.claude/projects/-Users-n8-git-graph/'
sid, a, b = sys.argv[1], sys.argv[2], sys.argv[3]; w = int(sys.argv[4]) if len(sys.argv) > 4 else 500
f = glob.glob(D + sid + '*.jsonl')[0]
for l in open(f):
    try: r = json.loads(l)
    except Exception: continue
    ts = r.get('timestamp') or ''
    if not (a <= ts <= b): continue
    m = r.get('message')
    if r.get('type') != 'assistant' or not isinstance(m, dict) or not isinstance(m.get('content'), list): continue
    for c in m['content']:
        if c.get('type') == 'text' and c.get('text', '').strip():
            print(ts[11:19], c['text'][:w].replace('\n', ' '))
