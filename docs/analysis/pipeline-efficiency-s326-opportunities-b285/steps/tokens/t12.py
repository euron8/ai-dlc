import sys, collections
sys.path.insert(0, '/private/tmp/claude-501/s/585330788598/scratchpad/tokens.VFGWt1')
from lib import *
R = load(324)
for role in ('adversary', 'remediator'):
    for name, lo, hi in (('pre 0.1276', '2026-11-22T17:44:05Z', '2026-11-28T02:52:18Z'), ('post 0.1276', '2026-11-28T02:52:18Z', '9')):
        v = [r for r in R if r['role'] == role and lo <= r['start'] < hi]
        rf = sum(1 for r in v for t in r['tools'] if t[0] == 'Read' and 'team-roles/' in (t[1] or ''))
        print(role, name, 'spawns', len(v), 'role-file Reads', rf)
