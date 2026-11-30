import sys, json, collections, statistics
sys.path.insert(0, '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tokens.kPVjzJ')
from lib import *
from t1lib import dol
EP = [('E0 pre-role-keys (engine 0.1177-0.1194)', '2026-11-21T00:58:34Z'), ('E1 0.1195-0.1226', '2026-11-22T17:44:05Z'),
      ('E2 0.1230-0.1265 (0.1229 chunk reads in)', '2026-11-27T04:23:22Z'), ('E3 0.1271-0.1273 (0.1268)', '2026-11-28T02:52:18Z'),
      ('E4 0.1277 (0.1276 round briefs)', '2026-11-29T03:38:39Z'), ('E5 0.1281 (0.1278)', '2026-11-30T00:00:00Z')]
def epoch(r):
    for i, (n, e) in enumerate(EP):
        if r['start'] < e: return i
    return len(EP) - 1
R3 = load(323); R4 = load(324)
for r in R3: r['ep'] = -1
for r in R4: r['ep'] = epoch(r)
names = {-1: 'S323 all'}; names.update({i: n for i, (n, e) in enumerate(EP)})
def F0(r):
    c = r['calls'][0]; return c[1] + c[2] + c[3]
def projblk(r):
    tl = r['comp'].get('tail') or []
    return bool(tl and tl[0][1][0] > 20000)
print('EPOCH table: spawns, calls, calls/spawn, $5m, $/spawn, cw M tok, cr M tok, cr/spawn K, medianF0 (all roles), proj-block share')
for ep in [-1] + list(range(len(EP))):
    v = [r for r in (R3 + R4) if r['ep'] == ep and r['calls']]
    if not v: continue
    nc = sum(len(r['calls']) for r in v)
    d = sum(dol(r, '5m') for r in v)
    print(f'{names[ep][:44]:44s} n {len(v):4d} calls {nc:6d} c/sp {nc/len(v):5.1f} $5m {d:7.1f} $/sp {d/len(v):5.2f} cwM {sum(r["cw"] for r in v)/1e6:6.1f} crM {sum(r["cr"] for r in v)/1e6:7.1f} cr/sp {sum(r["cr"] for r in v)/len(v)/1e3:6.0f}K medF0 {statistics.median(F0(r) for r in v):6.0f} proj {100*sum(projblk(r) for r in v)/len(v):4.0f}%')
print()
print('FIRST REQUEST tokens (in+cw+cr of call 1) median by role: S323 | E0 | E1 | E2-E5 (post)  [n]; and proj-block share, ntools, tools_bytes')
roles = collections.Counter(r['role'] for r in R3 + R4)
def grp(r):
    if r['ep'] == -1: return 'S323'
    if r['ep'] == 0: return 'E0'
    if r['ep'] == 1: return 'E1'
    return 'E2+'
for role, _ in roles.most_common(14):
    out = []
    for g in ('S323', 'E0', 'E1', 'E2+'):
        v = [r for r in (R3 + R4) if r['role'] == role and grp(r) == g and r['calls']]
        if not v: out.append('       -          '); continue
        cm = [r['comp'] for r in v if r['comp'].get('ntools') is not None]
        nt = statistics.median(c['ntools'] for c in cm) if cm else -1
        out.append(f'{statistics.median(F0(r) for r in v):6.0f}[{len(v):3d}] p{100*sum(projblk(r) for r in v)/len(v):3.0f}% t{nt:3.0f}')
    print(f'{role:24s}' + ' | '.join(out))
print()
# calls per spawn by role by group + first-request composition
print('role calls/spawn by group  S323 | E0 | E1 | E2+ ; cr tokens per spawn K')
for role, _ in roles.most_common(12):
    out = []
    for g in ('S323', 'E0', 'E1', 'E2+'):
        v = [r for r in (R3 + R4) if r['role'] == role and grp(r) == g and r['calls']]
        if not v: out.append('   -   '); continue
        out.append(f'{sum(len(r["calls"]) for r in v)/len(v):5.1f}c {sum(r["cr"] for r in v)/len(v)/1e3:5.0f}K ${sum(dol(r,"5m") for r in v)/len(v):5.2f}')
    print(f'{role:24s}' + ' | '.join(out))
print()
# role-file reads + whole reads per spawn, by epoch, for key roles
print('ROLE-FILE Read calls per spawn (path has team-roles/; incl denied) and denied share; whole large reads (no limit/offset) per spawn')
for role in ('adversary', 'remediator', 'dev', 'qa', 'architect', 'code-reviewer', 'tea', 'gate-adjudicator'):
    out = []
    for g in ('S323', 'E0', 'E1', 'E2+'):
        v = [r for r in (R3 + R4) if r['role'] == role and grp(r) == g and r['calls']]
        if not v: out.append('   -   '); continue
        rf = [t for r in v for t in r['tools'] if t[0] == 'Read' and 'team-roles/' in (t[1] or '')]
        den = sum(1 for t in rf if t[5])
        whole = sum(1 for r in v for t in r['tools'] if t[0] == 'Read' and t[2] is None and t[3] is None and not t[5] and (t[4] or 0) > 16000)
        chunk = sum(1 for r in v for t in r['tools'] if t[0] == 'Read' and t[3] is not None)
        allread = sum(1 for r in v for t in r['tools'] if t[0] == 'Read')
        out.append(f'rf{len(rf)/len(v):4.2f} den{den/max(1,len(rf))*100:3.0f}% wh{whole/len(v):4.2f} ch{chunk/max(1,allread)*100:3.0f}% rd{allread/len(v):4.1f}')
    print(f'{role:18s}' + ' | '.join(out))
