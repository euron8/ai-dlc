#!/usr/bin/env python3
"""usage: installed.py 0.1171.0 [0.1181.0 ...]
For each release version, print the first graph merge of an ai-dlc-update PR (self-update = engine scripts,
reconcile distribution = rulebook/steps/roles) whose TARGET version >= the release, as UTC time + graph sha.
Source: updates-all.txt (git log --all of graph, 'ai-dlc-update' subjects, only the merged '(#NNNN)' rows).
Before the first row, releases <= 0.1174.0 were installed before s324 (s323 close engine 0.1174.0)."""
import re, sys, datetime, os
here = os.path.dirname(os.path.abspath(__file__))
rows = []
for l in open(os.path.join(here, 'updates-all.txt')):
    t, sha, s = l.rstrip('\n').split('|', 2)
    m = re.search(r'(self-update|reconcile distribution) (\d+\.\d+\.\d+) \S+ (\d+\.\d+\.\d+).*\(#(\d+)\)$', s)
    if not m: continue
    d = datetime.datetime.fromisoformat(t).astimezone(datetime.timezone.utc)
    rows.append((d, m.group(1), m.group(3), sha, m.group(4)))
rows.sort()
def v(x): return tuple(int(p) for p in x.split('.'))
for arg in sys.argv[1:]:
    out = {}
    for d, kind, tgt, sha, pr in rows:
        if v(tgt) >= v(arg) and kind not in out:
            out[kind] = f"{kind.split()[0]}@{tgt} {d:%Y-%m-%dT%H:%MZ} {sha} #{pr}"
    print(arg, '|', ' ; '.join(out.values()) or 'NOT PULLED in window (after 0.1281.0 or none)')
