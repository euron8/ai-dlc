import pickle, collections, datetime as dt, bisect
R = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/reconcile.1TwBiS/'
rows, usage = pickle.load(open(open(R + 'dump_on.path').read().strip() + '/rows.pkl', 'rb'))
def T(s): return dt.datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
allr = collections.defaultdict(list)
for r in rows:
    if r['c'] != 'x': allr[r['s']].append(T(r['t']))
for s in allr: allr[s].sort()
def busy(r):
    e = T(r['t']); b = e - r['gap']
    for s, ts in allr.items():
        if s == r['s']: continue
        i = bisect.bisect_left(ts, b)
        if i < len(ts) and ts[i] < e: return True
    return False
for name, sel in (('pipeline g gaps>300 s324', lambda r: r['sp'] == 324 and r['bk'] == 'pipeline' and r['c'] == 'g' and r['gap'] > 300),
                  ('update-session o/g gaps>300 s324', lambda r: r['sp'] == 324 and r['bk'] == 'ai-dlc-update' and r['c'] in 'og' and r['gap'] > 300),
                  ('pipeline o gaps>300 s324 (the subject)', lambda r: r['sp'] == 324 and r['bk'] == 'pipeline' and r['c'] == 'o' and r['gap'] > 300)):
    Q = [r for r in rows if sel(r)]; n = sum(1 for r in Q if busy(r))
    print(name, 'gaps', len(Q), 'with another lead session active inside', n)
# are update sessions and pipeline sessions ever active within the same wall-clock hour? (control that overlap exists at all)
ph = set(); uh = set()
for r in rows:
    if r['sp'] == 324 and r['c'] == 'a':
        h = int(T(r['t']) // 3600)
        (ph if r['bk'] == 'pipeline' else uh).add(h) if r['bk'] in ('pipeline', 'ai-dlc-update') else None
print('hours with pipeline active records', len(ph), 'update-session active records', len(uh), 'both', len(ph & uh))
# positive control: a synthetic gap that spans a known record of an update session must read busy
u = [r for r in rows if r['bk'] == 'ai-dlc-update' and r['sp'] == 324 and r['c'] != 'x']
x = u[100]; syn = dict(s='SYNTH', t=x['t'], gap=30 * 60)
y = T(x['t'])
syn['t'] = dt.datetime.fromtimestamp(y + 600, dt.timezone.utc).strftime('%Y-%m-%dT%H:%M:%S.000Z')
print('positive control (synthetic 30-min gap covering a known update-session record):', busy(syn))
