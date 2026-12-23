#!/usr/bin/env python3 -I
"""Per sprint lead sessions: count, skills, hours, compactions, humans. Input units.jsonl."""
import json, collections
from datetime import datetime
T = lambda s: datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
O = '/private/tmp/claude-501/s/993211726063/scratchpad/out/'
U = [json.loads(l) for l in open(O + 'units.jsonl')]
for sp in (324, 325, 326, 327):
    L = [u for u in U if u['kind'] == 'lead' and u['sprint'] == sp]
    print('s%d lead sessions %d compactions %d humans %d' % (sp, len(L), sum(u['compactions'] for u in L), sum(u['humans'] for u in L)))
    for u in sorted(L, key=lambda u: u['first']):
        print('  ', u['sess'][:8], u['first'][5:16], u['last'][5:16], round((T(u['last']) - T(u['first'])) / 3600, 2), 'h', 'cmp', u['compactions'], 'hum', u['humans'], dict(u['skills']), sorted(set(k.split('|')[0] for k in u['tok']))[:8] if sp == 326 else '')
