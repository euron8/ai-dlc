"""gaps.py: s327 long agent-wait records (class g): distribution, and for each gap > MIN the agents alive in it."""
import sys, json, pickle, os, collections, datetime as dt
R = os.path.dirname(os.path.abspath(__file__)) + '/'
def T(s): return dt.datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
def I(x): return dt.datetime.fromtimestamp(x, dt.timezone.utc).strftime('%m-%d %H:%M')
rows, _ = pickle.load(open(R + 'v_defaults/rows.pkl', 'rb'))
sp = [json.loads(l) for l in open(R + 'v_defaults/spawns.jsonl')]
g = [(T(r['t']) - r['gap'], T(r['t']), r) for r in rows if r['sp'] == 327 and r['bk'] == 'pipeline' and r['c'] == 'g']
tot = sum(b - a for a, b, r in g)
for lo, hi in ((0, 600), (600, 1800), (1800, 3600), (3600, 1e9)):
    s = [b - a for a, b, r in g if lo < b - a <= hi]
    print('gaps %d-%s min: n=%d h=%.2f' % (lo / 60, 'inf' if hi > 1e8 else int(hi / 60), len(s), sum(s) / 3600))
print('total g h %.2f' % (tot / 3600))
for a, b, r in sorted((x for x in g if x[1] - x[0] > float(sys.argv[1]) * 60), key=lambda x: x[0]):
    s = r['s'][:8]
    al = [x for x in sp if x['sess'] == s and T(x['start']) < b and T(x['end']) > a]
    c = collections.Counter(x['role'] for x in al)
    print('\n%s -> %s %.0f min sess %s step %s | %s:%s | agents alive %d %s' % (I(a), I(b), (b - a) / 60, s, r['step'], r['ty'], 'tool_result' if r['tr'] else '', len(al), dict(c)))
    for x in sorted(al, key=lambda x: -(min(b, T(x['end'])) - max(a, T(x['start']))))[:3]:
        print('    %s %-22s run %.0f min (%s..%s) calls %d model %s | %s' % (x['unit'][6:14], x['role'], x['minutes'], I(T(x['start'])), I(T(x['end'])), x['calls'], x['model_ran'], x['description'][:80]))
    if al: print('    last agent end', I(max(T(x['end']) for x in al)), ' gap end', I(b))
