import pickle, json, collections, datetime as dt, bisect
R = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/reconcile.1TwBiS/'
S = R + '../'
ON = open(R + 'dump_on.path').read().strip(); O = S + 'out.efQCR6'
rows, usage = pickle.load(open(ON + '/rows.pkl', 'rb'))
def T(s): return dt.datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
edges = {}
for i, l in enumerate(open(O + '/edges.tsv')):
    if i == 0: continue
    n, e, sha, rule = l.rstrip('\n').split('\t'); edges[int(n)] = (T(e), e, rule)
# 1. a charged gap that starts before its sprint's lower edge
print('gaps crossing a sprint edge (record in sprint N, gap start before edge(N-1)): sprint | sess8 | label | class | gap h | start..end | pipeline?')
for r in rows:
    if r['c'] == 'x' or r['sp'] is None or r['sp'] - 1 not in edges: continue
    e = T(r['t']); b = e - r['gap']
    if b < edges[r['sp'] - 1][0] + 1 and r['gap'] > 300:
        print(r['sp'], r['s'][:8], r['step'], r['c'], r['why'], round(r['gap'] / 3600, 2), dt.datetime.fromtimestamp(b, dt.timezone.utc).strftime('%m-%d %H:%M'), r['t'][5:16], r['bk'])
# 2. pause spans: small vs big gaps
for sp in (323, 324):
    A = collections.Counter(); N = collections.Counter()
    for r in rows:
        if r['sp'] == sp and r['bk'] == 'pipeline' and r['c'] == 'o':
            k = (r['why'], 'le300' if r['gap'] <= 300 else 'gt300'); A[k] += r['gap']; N[k] += 1
    print('s%d op by reason x size (h, n):' % sp, {k: (round(v / 3600, 2), N[k]) for k, v in sorted(A.items())})
# 3. op wait overlapped by ANOTHER lead session's human prompt
hp = sorted((T(r['t']), r['s']) for r in rows if r['hp'] and not r['cs']); hpt = [x[0] for x in hp]
for sp in (323, 324):
    tot = ov = 0.0; n = 0
    for r in rows:
        if r['sp'] == sp and r['bk'] == 'pipeline' and r['c'] == 'o' and r['gap'] > 300:
            e = T(r['t']); b = e - r['gap']; lo = bisect.bisect_right(hpt, b); hi = bisect.bisect_left(hpt, e)
            tot += r['gap']
            if any(x[1] != r['s'] for x in hp[lo:hi]): ov += r['gap']; n += 1
    print(f's{sp} op gaps >300s: {tot/3600:.2f} h; of which another lead session received a human prompt inside the gap: {ov/3600:.2f} h ({n} gaps)')
# 4. fork copies and tails
for sp in (323, 324):
    X = collections.Counter(); H = collections.Counter()
    for r in rows:
        if r['sp'] == sp and r['c'] == 'x': X[(r['bk'], r['why'])] += 1; H[(r['bk'], r['why'])] += r['gap']
    print('s%d x records:' % sp, {k: (v, round(H[k] / 3600, 2)) for k, v in X.items()})
# 5. units that loaded the update skill
us = collections.Counter();
for l in open(O + '/units.jsonl'):
    u = json.loads(l)
    if u['kind'] == 'lead' and u['skills'].get('ai-dlc-update'): us[u['sprint']] += 1
print('lead units with the ai-dlc-update skill marker, by unit.sprint:', dict(sorted(us.items())))
# 6. session count with s324 records by bucket
for sp in (323, 324):
    d = collections.defaultdict(set)
    for r in rows:
        if r['sp'] == sp and r['c'] != 'x': d[r['bk']].add(r['s'])
    print('s%d sessions with charged records:' % sp, {k: len(v) for k, v in d.items()})
