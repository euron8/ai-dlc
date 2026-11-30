import pickle, collections, datetime as dt, bisect
R = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/reconcile.1TwBiS/'
ON = open(R + 'dump_on.path').read().strip()
rows, usage = pickle.load(open(ON + '/rows.pkl', 'rb'))
def T(s): return dt.datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
def night_overlap(b, e, h0=4, h1=14):
    """seconds of [b,e] inside daily h0:00Z..h1:00Z (23:00-09:00 at UTC-5)"""
    tot = 0.0
    d = dt.datetime.fromtimestamp(b, dt.timezone.utc).replace(hour=0, minute=0, second=0, microsecond=0) - dt.timedelta(days=1)
    while d.timestamp() < e:
        a0 = d.timestamp() + h0 * 3600; a1 = d.timestamp() + h1 * 3600
        tot += max(0.0, min(e, a1) - max(b, a0)); d += dt.timedelta(days=1)
    return tot
allr = collections.defaultdict(list)
for r in rows:
    if r['c'] != 'x': allr[r['s']].append(T(r['t']))
for s in allr: allr[s].sort()
for sp in (323, 324):
    Q = [r for r in rows if r['sp'] == sp and r['bk'] == 'pipeline' and r['c'] == 'o' and r['gap'] > 300]
    tot = sum(r['gap'] for r in Q); night = 0.0; busy = 0.0; nb = 0
    for r in Q:
        e = T(r['t']); b = e - r['gap']; night += night_overlap(b, e)
        # another lead session has a charged record strictly inside the gap
        if any(s != r['s'] and (lambda ts: ts and bisect.bisect_left(ts, b) < len(ts) and ts[bisect.bisect_left(ts, b)] < e)(ts) for s, ts in allr.items()): busy += r['gap']; nb += 1
    allg = sum(r['gap'] for r in rows if r['sp'] == sp and r['bk'] == 'pipeline' and r['c'] == 'o')
    print(f"s{sp}: op gaps >300s {tot/3600:.1f} h (of op total {allg/3600:.1f}); inside 04:00Z-14:00Z (23:00-09:00 UTC-5) {night/3600:.1f} h; gaps with another lead session active inside {busy/3600:.1f} h ({nb} gaps)")
# longest op gaps by local start hour
Q = sorted([r for r in rows if r['sp'] == 324 and r['bk'] == 'pipeline' and r['c'] == 'o'], key=lambda r: -r['gap'])[:10]
print('top-10 total', round(sum(r['gap'] for r in Q) / 3600, 1), 'h of which inside 04:00Z-14:00Z', round(sum(night_overlap(T(r['t']) - r['gap'], T(r['t'])) for r in Q) / 3600, 1))
# remove the sprint-edge artifact and the overnight part
