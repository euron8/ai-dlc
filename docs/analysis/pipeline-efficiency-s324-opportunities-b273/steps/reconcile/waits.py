"""waits.py: item 6 and 7 numbers for s324 (and s323 for item 7), from the defaults dump."""
import pickle, json, collections, datetime as dt, bisect, sys
R = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/reconcile.1TwBiS/'
S = R + '../'
ON = open(R + 'dump_on.path').read().strip(); O = S + 'out.efQCR6'
rows, usage = pickle.load(open(ON + '/rows.pkl', 'rb'))
def T(s): return dt.datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
def iso(x): return dt.datetime.fromtimestamp(x, dt.timezone.utc).strftime('%Y-%m-%d %H:%MZ')
units = {}
for l in open(O + '/units.jsonl'):
    u = json.loads(l)
    if u['kind'] == 'lead': units[u['sess']] = u
sp = 324
P = [r for r in rows if r['sp'] == sp and r['bk'] == 'pipeline' and r['c'] != 'x']
tot = sum(r['gap'] for r in P)
print('s324 pipeline elapsed h', round(tot / 3600, 2), ' o', round(sum(r['gap'] for r in P if r['c'] == 'o') / 3600, 2), ' g', round(sum(r['gap'] for r in P if r['c'] == 'g') / 3600, 2))
# per session
ps = collections.defaultdict(collections.Counter); span = {}
for r in P:
    ps[r['s']][r['c']] += r['gap']; ps[r['s']]['n'] += 1
    a = span.setdefault(r['s'], [r['t'], r['t']]); a[0] = min(a[0], r['t']); a[1] = max(a[1], r['t'])
print('\nper pipeline lead session (s324): sess8 first last | elapsed op-wait active agent-wait (h) | records')
for s, c in sorted(ps.items(), key=lambda x: span[x[0]][0]):
    el = sum(c[k] for k in 'aog')
    print(f"{s[:8]} {span[s][0][:16]} {span[s][1][:16]} | {el/3600:6.2f} {c['o']/3600:6.2f} {c['a']/3600:6.2f} {c['g']/3600:5.2f} | {c['n']}")
# op wait by reason
why = collections.Counter(); cnt = collections.Counter()
for r in P:
    if r['c'] == 'o': why[r['why']] += r['gap']; cnt[r['why']] += 1
print('\nop wait by reason (h, n gaps):', {k: (round(v / 3600, 2), cnt[k]) for k, v in why.items()})
# op wait by step row (label, not merged)
bys = collections.Counter()
for r in P:
    if r['c'] == 'o': bys[r['step']] += r['gap']
print('op wait by label:', {k: round(v / 3600, 2) for k, v in sorted(bys.items(), key=lambda x: -x[1])})
# top single operator waits, with concurrency check
hp = []   # human prompts of every lead session, any bucket
for r in rows:
    if r['hp'] and not r['cs']: hp.append((T(r['t']), r['s'], r['bk']))
hp.sort(); hpt = [x[0] for x in hp]
allr = collections.defaultdict(list)
for r in rows:
    if r['c'] != 'x': allr[r['s']].append(T(r['t']))
for s in allr: allr[s].sort()
O_ = sorted([r for r in P if r['c'] == 'o'], key=lambda r: -r['gap'])
print('\nten longest single operator-wait gaps (s324, pipeline): rank | start..end UTC | h | sess8 | label | reason | other-session human prompts inside window (sess8:bucket) | other lead sessions with ANY record inside window')
out = []
for i, r in enumerate(O_[:25]):
    e = T(r['t']); b = e - r['gap']
    lo = bisect.bisect_right(hpt, b); hi = bisect.bisect_left(hpt, e)
    oth = collections.Counter((x[1][:8], x[2]) for x in hp[lo:hi] if x[1] != r['s'])
    anyr = [s[:8] for s, ts in allr.items() if s != r['s'] and ts and ts[bisect.bisect_left(ts, b):bisect.bisect_left(ts, b) + 1] and ts[bisect.bisect_left(ts, b)] < e]
    print(f"{i+1:2d} | {iso(b)}..{iso(e)} | {r['gap']/3600:5.2f} | {r['s'][:8]} | {r['step']} | {r['why']} | {dict(oth)} | {anyr}")
    out.append(dict(rank=i + 1, start=b, end=e, gap=r['gap'], sess=r['s'], step=r['step'], why=r['why'], t=r['t']))
json.dump(out, open(R + 'top_waits.json', 'w'))
# sensitivity
print('\ncap sensitivity, s324 pipeline elapsed (h): cap N | op-gaps capped (n) | elapsed if op waits capped at N | elapsed if every wait gap (op and agent) capped at N')
for N in (1, 2, 4):
    cap = N * 3600
    o_cut = sum(max(0, r['gap'] - cap) for r in P if r['c'] == 'o'); no = sum(1 for r in P if r['c'] == 'o' and r['gap'] > cap)
    g_cut = sum(max(0, r['gap'] - cap) for r in P if r['c'] == 'g'); ng = sum(1 for r in P if r['c'] == 'g' and r['gap'] > cap)
    print(f"N={N} h | op gaps over cap {no}, agent gaps over cap {ng} | {(tot-o_cut)/3600:.1f} (removes {o_cut/3600:.1f}) | {(tot-o_cut-g_cut)/3600:.1f} (removes {(o_cut+g_cut)/3600:.1f})")
print('control: uncapped', round(tot / 3600, 2))
# same for s323 for comparison
P3 = [r for r in rows if r['sp'] == 323 and r['bk'] == 'pipeline' and r['c'] != 'x']; t3 = sum(r['gap'] for r in P3)
for N in (1, 2, 4):
    cap = N * 3600; oc = sum(max(0, r['gap'] - cap) for r in P3 if r['c'] == 'o'); gc = sum(max(0, r['gap'] - cap) for r in P3 if r['c'] == 'g')
    print(f"s323 N={N}: op-capped {(t3-oc)/3600:.1f}, all capped {(t3-oc-gc)/3600:.1f}, uncapped {t3/3600:.1f}")
# distribution of op gaps
for sp_ in (323, 324):
    Q = [r['gap'] / 3600 for r in rows if r['sp'] == sp_ and r['bk'] == 'pipeline' and r['c'] == 'o']
    Q.sort(reverse=True)
    print(f's{sp_} op gaps: n {len(Q)} total {sum(Q):.1f} h; top1 {Q[0]:.1f} top5 {sum(Q[:5]):.1f} top10 {sum(Q[:10]):.1f}; n over 1h {sum(1 for x in Q if x>1)} over 4h {sum(1 for x in Q if x>4)}')
# removed (x) hours
for sp_ in (323, 324):
    X = [r for r in rows if r['sp'] == sp_ and r['bk'] == 'pipeline' and r['c'] == 'x']
    print(f's{sp_} pipeline x records', len(X), dict(collections.Counter(r['why'] for r in X)))
# item 7: update sessions
print('\nitem 7: lead sessions by bucket with records in the sprint window (non-x charges)')
for sp_ in (323, 324):
    for bk in ('ai-dlc-update', 'other', 'pipeline'):
        Q = [r for r in rows if r['sp'] == sp_ and r['bk'] == bk and r['c'] != 'x']
        ss = {r['s'] for r in Q}
        c = collections.Counter();
        for r in Q: c[r['c']] += r['gap']; c['comp'] += 1 if r['cs'] else 0
        seen = set(); calls = 0
        for u in usage:
            if u['sp'] == sp_ and u['s'] in {s for s in ss}:
                k = (u['u'], u['mid'])
                if k in seen: continue
                seen.add(k); calls += 1
        el = (c['a'] + c['o'] + c['g']) / 3600
        print(f"s{sp_} {bk}: sessions {len(ss)} | elapsed {el:.2f} h = active {c['a']/3600:.2f} + op {c['o']/3600:.2f} + agent {c['g']/3600:.2f} | lead calls {calls} | compactions {c['comp']}")
# update sessions s324 listing
print('\ns324 update sessions: sess8 first..last | elapsed h | op h | calls? skills-load count | units.sprint')
for s in sorted({r['s'] for r in rows if r['sp'] == 324 and r['bk'] == 'ai-dlc-update'}, key=lambda s: min(r['t'] for r in rows if r['s'] == s)):
    Q = [r for r in rows if r['s'] == s and r['sp'] == 324 and r['c'] != 'x']
    if not Q: continue
    c = collections.Counter()
    for r in Q: c[r['c']] += r['gap']
    print(s[:8], min(r['t'] for r in Q)[:16], max(r['t'] for r in Q)[:16], round(sum(c[k] for k in 'aog') / 3600, 2), round(c['o'] / 3600, 2), units[s]['skills'].get('ai-dlc-update'), units[s]['sprint'])
