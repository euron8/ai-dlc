import json, glob, os, collections, datetime as dt
base = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
W = [
 ('readiness+epics', '2026-11-24T01:29', '2026-11-24T02:43'),
 ('party seats', '2026-11-24T02:43', '2026-11-24T03:03:30'),
 ('party repair1+rerun+repair2', '2026-11-24T03:03:30', '2026-11-24T03:58'),
 ('party serial tail', '2026-11-24T03:58', '2026-11-24T04:33'),
 ('lane11 + fan-in + rulings', '2026-11-24T12:00', '2026-11-24T15:11'),
 ('elicitation + repair + serial', '2026-11-24T15:11', '2026-11-24T16:03'),
 ('p1 + repair + serial', '2026-11-24T16:03', '2026-11-24T16:51'),
 ('p2 + repair + serial', '2026-11-24T16:51', '2026-11-24T17:27'),
 ('p3 + repair', '2026-11-24T17:27', '2026-11-24T17:56'),
 ('p4 + repair', '2026-11-24T17:56', '2026-11-24T18:53'),
 ('p5', '2026-11-24T18:53', '2026-11-24T19:01'),
 ('strategy author+bind', '2026-11-24T19:01', '2026-11-24T19:34'),
 ('strategy p1,p2 + repairs', '2026-11-24T19:34', '2026-11-24T20:46'),
 ('story gate', '2026-11-24T20:46', '2026-11-24T21:20'),
]
uses = {}; errs = set(); ts = {}
for fn in glob.glob(base + '*.jsonl'):
    for l in open(fn):
        try: d = json.loads(l)
        except: continue
        t = d.get('timestamp', '')
        if not ('2026-11-24T01:00' <= t <= '2026-11-24T21:30'): continue
        c = d.get('message', {}).get('content')
        if not isinstance(c, list): continue
        for x in c:
            if x.get('type') == 'tool_use': uses[x['id']] = (t, x['name'])
            elif x.get('type') == 'tool_result':
                if x.get('is_error'): errs.add(x['tool_use_id'])
                ts[x['tool_use_id']] = 1
res = []
for name, a, b in W:
    c = collections.Counter()
    for i, (t, nm) in uses.items():
        if a <= t < b and i in ts and i not in errs:
            c[nm if nm in ('Bash', 'Read', 'Agent', 'Edit', 'Write') else 'other'] += 1
    print(name.ljust(32), sum(c.values()), dict(c))
