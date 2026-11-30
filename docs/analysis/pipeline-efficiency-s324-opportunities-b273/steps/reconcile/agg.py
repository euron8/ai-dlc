"""agg.py DUMPDIR EXTRACTOUT -> pickle of per-record rows + aggregates. DUMPDIR holds recs.jsonl (patched extractor), EXTRACTOUT the
committed run (units.jsonl, steps.csv, spawns.jsonl) at the same switches. Prints controls."""
import sys, json, csv, collections, bisect, pickle, os
D, O = sys.argv[1], sys.argv[2]
T0 = None
import datetime as dt
def T(s): return dt.datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
# bucket rule = analyze.py
bucket = {}
for l in open(O + '/units.jsonl'):
    u = json.loads(l)
    if u['kind'] != 'lead': continue
    stepped = any(k.split('|', 1)[0] != 'pre-step' for k in u['tok'])
    bucket[u['sess']] = 'pipeline' if stepped else ('ai-dlc-update' if u['skills'].get('ai-dlc-update') else 'other')
# running-agent union (every spawn, every sprint), as build_true.py
iv = sorted((T(json.loads(l)['start']), T(json.loads(l)['end'])) for l in open(O + '/spawns.jsonl'))
m = []
for a, b in iv:
    if m and a <= m[-1][1]: m[-1][1] = max(m[-1][1], b)
    else: m.append([a, b])
starts = [x[0] for x in m]
def overlap(a, b):
    if b <= a: return 0.0
    i = max(0, bisect.bisect_right(starts, a) - 1); tot = 0.0
    while i < len(m) and m[i][0] < b:
        tot += max(0.0, min(b, m[i][1]) - max(a, m[i][0])); i += 1
    return tot
rows = []; usage = []
for l in open(D + '/recs.jsonl'):
    r = json.loads(l)
    if r.get('k') == 'u': usage.append(r); continue
    r['bk'] = bucket.get(r['s'], '?')
    r['step'] = r['ky'][0]
    if r['c'] == 'a':
        if r['ty'] == 'assistant': sub = 'model'
        elif r['tr']: sub = 'tool'
        else:
            tt = T(r['t']); ov = overlap(tt - r['gap'], tt)
            sub = 'waitag' if ov >= r['gap'] / 2 else 'idle'
        r['sub'] = sub
    else: r['sub'] = None
    rows.append(r)
pickle.dump((rows, usage), open(D + '/rows.pkl', 'wb'))
# ---- control: aggregate vs steps.csv
A = collections.defaultdict(lambda: collections.Counter())
for r in rows:
    if r['c'] == 'x' or r['sp'] is None: continue
    k = (r['sp'], r['bk'], r['step'])
    A[k]['a' if r['c'] == 'a' else r['c']] += r['gap']
    if r['cs']: A[k]['comp'] += 1
seen = set()
for u in usage:
    k = (u['sp'], bucket.get(u['s'], '?'), u['ky'][0])
    if (u['u'], u['mid'], k) in seen: continue
    seen.add((u['u'], u['mid'], k)); A[k]['calls'] += 1
bad = 0; n = 0
SC = {}
for r in csv.DictReader(open(O + '/steps.csv')):
    k = (int(r['sprint']), r['bucket'], r['step'])
    SC[k] = r
    calls = sum(float(v or 0) for c, v in r.items() if c.startswith('lead_') and c.endswith('_calls'))
    a = A.get(k, collections.Counter())
    n += 1
    d = [abs(a['a'] / 3600 - float(r['active_h'])), abs(a['o'] / 3600 - float(r['op_wait_h'])), abs(a['g'] / 3600 - float(r['agent_wait_h'])),
         abs(a['calls'] - calls), abs(a['comp'] - float(r['compactions']))]
    if max(d[:3]) > 0.0006 or d[3] > 0 or d[4] > 0:
        bad += 1
        if bad <= 12: print('DIFF', k, [round(x, 4) for x in d])
# rows in A without a steps.csv row
extra = [k for k in A if k not in SC and (A[k]['a'] + A[k]['o'] + A[k]['g'] + A[k]['calls']) > 0]
print('control(a):', os.path.basename(D), 'steps.csv rows', n, 'rows differing', bad, 'dump rows absent from steps.csv', len(extra), extra[:5])
print('records', len(rows), 'usage', len(usage), collections.Counter(r['c'] for r in rows))
