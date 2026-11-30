import sys, statistics, collections
sys.path.insert(0, '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tokens.kPVjzJ')
from lib import *
R3 = load(323); R4 = load(324)
def g(r):
    if r in R3: return 'S323'
    if r['start'] < '2026-11-21T00:58:34Z': return 'E0'
    if r['start'] < '2026-11-22T17:44:05Z': return 'E1'
    return 'E2+'
ids3 = set(id(r) for r in R3)
def gg(r, s3):
    return 'S323' if s3 else ('E0' if r['start'] < '2026-11-21T00:58:34Z' else 'E1' if r['start'] < '2026-11-22T17:44:05Z' else 'E2+')
print('role grp n | medF0 tokens | tools_bytes | sys_bytes | tail[0] block bytes (first user msg parts) | tail len | brief(last block of 1st user)')
for role in ('adversary','remediator','dev','dev-escalated','qa','architect','tea','code-reviewer','gate-adjudicator','pm','sm','ops'):
    for grp in ('S323','E1','E2+'):
        v = [r for r in (R3 if grp=='S323' else R4) if r['role']==role and r['calls'] and r['comp'].get('sys') is not None and (grp=='S323' or gg(r,False)==grp)]
        if len(v)<3: continue
        f0 = statistics.median(r['calls'][0][1]+r['calls'][0][2]+r['calls'][0][3] for r in v)
        tb = statistics.median(r['comp']['tools_bytes'] for r in v)
        sb = statistics.median(sum(r['comp']['sys']) for r in v)
        t0 = [r['comp']['tail'][0][1] for r in v if r['comp'].get('tail')]
        nb = statistics.median(len(x) for x in t0) if t0 else 0
        sz = statistics.median(sum(x) for x in t0) if t0 else 0
        first = statistics.median(x[0] for x in t0) if t0 else 0
        last = statistics.median(x[-1] for x in t0) if t0 else 0
        tl = statistics.median(len(r['comp']['tail']) for r in v if r['comp'].get('tail'))
        print(f'{role:18s}{grp:5s} {len(v):4d} | F0 {f0:6.0f} | tools {tb:6.0f} | sys {sb:6.0f} | user0 blocks {nb:3.0f} total {sz:7.0f} first {first:6.0f} last {last:6.0f} | tail msgs {tl:3.0f}')
