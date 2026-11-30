import sys, json, collections, statistics, re
sys.path.insert(0, '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tokens.kPVjzJ')
from lib import *
from t1lib import dol
S = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
meta = {}
for l in open(S + 'spawns.jsonl'):
    r = json.loads(l)
    if r['sprint'] in (323, 324): meta[r['unit']] = r
RS = {323: load(323), 324: load(324)}
for s, R in RS.items():
    for r in R:
        m = meta[r['unit']]; r['desc'] = m['description']; r['ft'] = m.get('final_text') or ''; r['min'] = m['minutes']
        r['d5'] = dol(r, '5m'); r['stepb'] = r['step'].split('[')[0]
for s, R in RS.items():
    tot = sum(r['d5'] for r in R)
    print(f'\n######## s{s} total $5m {tot:.1f}')
    cell = collections.defaultdict(lambda: [0, 0, 0.0])
    for r in R:
        c = cell[(r['role'], r['step'])]; c[0] += 1; c[1] += len(r['calls']); c[2] += r['d5']
    print('TOP10 (role, step) cells by $5m:')
    for k, v in sorted(cell.items(), key=lambda kv: -kv[1][2])[:10]:
        print(f'  {k[0]:22s} {k[1][:38]:38s} n {v[0]:4d} calls {v[1]:5d} ${v[2]:6.1f} ({100*v[2]/tot:.1f}%)')
    print('TOP10 single spawns:')
    for r in sorted(R, key=lambda r: -r['d5'])[:10]:
        print(f'  ${r["d5"]:5.2f} {r["role"]:20s} {r["model"]:6s} {r["step"][:30]:30s} calls {len(r["calls"]):3d} {r["min"]:5.1f}min | {r["desc"][:60]} | final: {r["ft"][:70]!r}')
    # unproductive
    err = [r for r in R if r['ft'].startswith('API Error') or r['ft'].lstrip().startswith('API Error')]
    ctl = [r for r in R if 'zzqqnever' in r['ft']]
    print(f'API-error finals (startswith "API Error"): {len(err)} spawns ${sum(r["d5"] for r in err):.1f} {sum(r["min"] for r in err):.0f} min; control zzqqnever {len(ctl)}; control "ok finals" {sum(1 for r in R if r["ft"] and not r["ft"].startswith("API Error"))}')
    rl = [r for r in R if re.search(r'rate.?limit|temporarily limiting', r['ft'][:300], re.I)]
    print(f'  of which text matches rate-limit: {len(rl)}; any rate-limit-in-first-300 chars: {len(rl)}')
    emp = [r for r in R if len(r['ft'].strip()) < 40 and r not in err]
    print(f'short finals (<40 chars, not API error): {len(emp)} ${sum(r["d5"] for r in emp):.1f}; sample {[r["ft"][:40] for r in emp[:4]]}')
    byk = collections.defaultdict(list)
    for r in R: byk[(r['role'], r['stepb'], r['desc'].strip().lower())].append(r)
    dup = [(k, v) for k, v in byk.items() if len(v) > 1]
    extra = [r for k, v in dup for r in sorted(v, key=lambda r: r['start'])[1:]]
    print(f'SAME role+step+description: {len(dup)} keys, extra spawns {len(extra)} ${sum(r["d5"] for r in extra):.1f}; top: ' + '; '.join(f'{k[0]}/{k[2][:30]} x{len(v)}' for k, v in sorted(dup, key=lambda kv: -len(kv[1]))[:5]))
    # restart signal: API error then same desc later
    errk = {(r['role'], r['stepb'], r['desc'].strip().lower()) for r in err}
    redo = [r for r in R if (r['role'], r['stepb'], r['desc'].strip().lower()) in errk and r not in err]
    print(f'  re-dispatched after an API error (same role/step/desc later success): {len(redo)}')
    # compaction inside spawns
    comp = []
    for r in R:
        cs = r['calls']; prev = None; k = 0
        for c in cs:
            ctx = c[1] + c[2] + c[3]
            if prev and ctx < 0.6 * prev and prev > 60000: k += 1
            prev = ctx
        if k: comp.append((r, k))
    print(f'spawns with a context drop >40% from >60K (compaction signal): {len(comp)}; by role: {collections.Counter(r["role"] for r, k in comp).most_common(5)}')
    # split upper bound
    sav = collections.defaultdict(float); nl = collections.Counter(); hand = 4000
    for r in R:
        n = len(r['calls'])
        if n < 40: continue
        a, b, c, d = r['p']; d5 = D5r = {'opus': 5, 'sonnet': 2.5}.get(r['model'], 0)
        ctx = [x[1] + x[2] + x[3] for x in r['calls']]
        k = n // 2; F = ctx[0]
        drop = max(0, ctx[k] - F - hand)
        sv = (n - k - 1) * drop * c / 1e6 - (F + hand) * (d5 - c) / 1e6 * 0 - (F + hand) * d5 / 1e6
        # new spawn pays its first-request write F+hand at write rate, then reads; old tail call chain saved drop per call
        if sv > 0: sav[r['role']] += sv; nl[r['role']] += 1
    print('SPLIT AT MIDPOINT upper bound (spawns >=40 calls; handoff 4K tokens; $ per role; n):', {k: (round(v, 1), nl[k]) for k, v in sorted(sav.items(), key=lambda kv: -kv[1])[:6]}, 'total', round(sum(sav.values()), 1))
    # biggest call counts
    big = sorted(R, key=lambda r: -len(r['calls']))[:5]
    print('most calls:', [(r['role'], len(r['calls']), round(r['d5'], 1), max(x[1] + x[2] + x[3] for x in r['calls'])) for r in big])
    byrole = collections.defaultdict(list)
    for r in R: byrole[r['role']].append(r)
    print('role: spawns, mean calls, p90 calls, mean max-context K, mean cr share of $')
    for role, v in sorted(byrole.items(), key=lambda kv: -sum(r['d5'] for r in kv[1]))[:9]:
        ns = sorted(len(r['calls']) for r in v)
        print(f'  {role:22s} {len(v):4d} {statistics.mean(ns):5.1f} {ns[int(.9*len(ns))]:4d} {statistics.mean(max(x[1]+x[2]+x[3] for x in r["calls"]) for r in v if r["calls"])/1e3:6.0f}K')
    # denied reads
    den = 0; dd = 0.0; ndenied_calls = 0
    for r in R:
        calls = r['calls']
        per = collections.Counter(); tot_t = collections.Counter()
        for t in r['tools']: tot_t[t[6]] += 1
        for t in r['tools']:
            if t[5]:
                den += 1
                c = calls[t[6]]; a, b, cr_, d = r['p']
                d5 = {'opus': 5, 'sonnet': 2.5}.get(r['model'], 0)
                dd += (c[1] * a + c[4] * b + c[3] * cr_ + c[2] * d5) / 1e6 / max(1, tot_t[t[6]])
    print(f'is_error tool results: {den} calls; their apportioned call cost $ {dd:.1f}')
    ern = collections.Counter(t[0] for r in R for t in r['tools'] if t[5])
    print('  is_error by tool:', ern.most_common(5))
