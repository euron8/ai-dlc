import sys, json, collections, statistics
sys.path.insert(0, '/private/tmp/claude-501/s/585330788598/scratchpad/tokens.VFGWt1')
from lib import *
from t1lib import dol, D5
BPT = 2.5
RATE="1h"
SP = (324, 325, 326)
SK_BASE = 4900   # bytes of the non-skills part of the tail system block (deferred tools + env + advisor), measured on a remediator-326 request: 34969 total, skills list 30026
def eff_first(r):
    c = r['calls'][0]; a, b, cr, cw1 = r['p']; w = (r["p"][3] if RATE=="1h" else D5.get(r["model"],0))
    F = c[1] + c[2] + c[3]
    return (c[1] * a + c[2] * w + c[3] * cr) / max(F, 1), F
def comp_cost(r, tokens):
    """$ of `tokens` that sit in the first request and ride every call"""
    ef, F = eff_first(r); n = len(r['calls']); cr = r['p'][2]
    return tokens * (ef + (n - 1) * cr) / 1e6
out = []
for s in SP:
    R = [r for r in load(s) if r['calls'] and r['comp'].get('sys') is not None and r['comp'].get('tail')]
    tot5 = sum(dol(r, '5m') for r in load(s))
    comp = collections.defaultdict(lambda: collections.defaultdict(float))
    cnt = collections.Counter(); med = collections.defaultdict(list)
    for r in R:
        ef, F = eff_first(r)
        tl = r['comp']['tail']
        usr = tl[0][1] if tl and tl[0][0] == 'user' else []
        sysb = [t for t in tl if t[0] == 'system']
        proj = usr[0] if usr and usr[0] > 20000 else 0
        skl = 0
        if sysb and sysb[0][1][0] > 20000: skl = sysb[0][1][0] - SK_BASE
        role_c = sum(r['comp']['sys']) - 62
        tools = r['comp']['tools_bytes']
        vis = proj + skl + role_c + 62 + tools
        other = F * BPT - vis
        d = {'projblock': proj, 'skills': skl, 'rolecontract': role_c, 'tools': tools, 'other': other}
        for k, v in d.items():
            comp[r['role']][k] += comp_cost(r, v / BPT)
            comp['_ALL'][k] += comp_cost(r, v / BPT)
            if k != 'other': pass
        comp[r['role']]['_n'] += 1; comp['_ALL']['_n'] += 1
        comp[r['role']]['_tot5'] += dol(r, '5m'); comp['_ALL']['_tot5'] += dol(r, '5m')
        med[r['role']].append(F)
    print(f'=== s{s}: spawns {len(R)} total$5m(all spawns) {tot5:.1f}')
    print('role                      n   medF0K   projblk  skills  rolectr  tools  other  ($5m)  of role$')
    for k in sorted(comp, key=lambda k: -comp[k]['_tot5']):
        v = comp[k]
        if v['_n'] < 3 and k != '_ALL': continue
        m = statistics.median(med[k]) / 1e3 if k in med else 0
        print(f'{k:24s} {int(v["_n"]):4d} {m:7.1f} {v["projblock"]:8.1f} {v["skills"]:7.1f} {v["rolecontract"]:7.1f} {v["tools"]:6.1f} {v["other"]:6.1f}  {v["_tot5"]:7.1f}')
    # summed components share
    a = comp['_ALL']; sm = a['projblock'] + a['skills'] + a['rolecontract'] + a['tools'] + a['other']
    print(f'   ALL components sum {sm:.1f} (= fixed first-request context at 5m); skills {a["skills"]:.1f} proj {a["projblock"]:.1f} role {a["rolecontract"]:.1f} tools {a["tools"]:.1f} other {a["other"]:.1f}')
