import sys, statistics, collections
sys.path.insert(0, '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tokens.kPVjzJ')
from lib import *
B = ['2026-11-21T00:58:34Z', '2026-11-22T17:44:05Z', '2026-11-27T04:23:22Z', '2026-11-28T02:52:18Z', '2026-11-29T03:38:39Z', '9']
N = ['E0', 'E1', 'E2', 'E3', 'E4', 'E5']
R3 = load(323); R4 = load(324)
def ep(r):
    for i, b in enumerate(B):
        if r['start'] < b: return N[i]
G = collections.defaultdict(list)
for r in R3: G['S323'].append(r)
for r in R4: G[ep(r)].append(r)
print('grp n  reads/spawn  denied-reads/spawn(Read is_error)  denied-ctx_execute?  Read calls with limit share  >16K-char whole results/spawn  role-file reads/spawn  denied role-file/spawn  Read results total MB/spawn')
for g in ['S323', 'E0', 'E1', 'E2', 'E3', 'E4', 'E5']:
    v = G[g]; n = len(v)
    rd = [t for r in v for t in r['tools'] if t[0] == 'Read']
    den = [t for t in rd if t[5]]
    lim = [t for t in rd if t[3] is not None]
    wh = [t for t in rd if t[2] is None and t[3] is None and not t[5] and (t[4] or 0) > 16000]
    rf = [t for t in rd if 'team-roles/' in (t[1] or '')]
    rfd = [t for t in rf if t[5]]
    mb = sum((t[4] or 0) for t in rd if not t[5]) / 1e6
    print(f'{g:5s} {n:5d} {len(rd)/n:5.2f} {len(den)/n:5.2f} lim {100*len(lim)/max(1,len(rd)):4.0f}% wh {len(wh)/n:5.2f} rf {len(rf)/n:4.2f} rfden {len(rfd)/n:4.2f} MB/sp {mb/n:5.3f}  calls/sp {sum(len(r["calls"]) for r in v)/n:5.1f}')
