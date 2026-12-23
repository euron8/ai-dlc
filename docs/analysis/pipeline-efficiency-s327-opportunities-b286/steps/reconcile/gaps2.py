"""gaps2.py SPRINT: class-g records split by (an agent alive in the gap?), by step, and agents in the named spans."""
import sys, json, pickle, os, collections, datetime as dt
R = os.path.dirname(os.path.abspath(__file__)) + '/'
def T(s): return dt.datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
def I(x): return dt.datetime.fromtimestamp(x, dt.timezone.utc).strftime('%m-%d %H:%M')
rows, _ = pickle.load(open(R + 'v_defaults/rows.pkl', 'rb'))
spw = [json.loads(l) for l in open(R + 'v_defaults/spawns.jsonl')]
SP = int(sys.argv[1])
by = collections.Counter(); n = collections.Counter(); steps = collections.Counter(); rec = []
for r in rows:
    if r['sp'] != SP or r['bk'] != 'pipeline' or r['c'] != 'g': continue
    a, b = T(r['t']) - r['gap'], T(r['t'])
    cov = sum(max(0, min(b, T(x['end'])) - max(a, T(x['start']))) for x in spw if x['sess'] == r['s'][:8])
    k = 'no agent alive' if cov <= 0 else ('agents alive < half the gap' if cov < r['gap'] / 2 else 'agents alive >= half')
    by[k] += r['gap']; n[k] += 1
    if k != 'agents alive >= half': rec.append((r['gap'], I(a), r['s'][:8], r['step'], r['ty']))
print('s%d class g h:' % SP, {k: (n[k], round(v / 3600, 2)) for k, v in by.items()}, 'total', round(sum(by.values()) / 3600, 2))
for x in sorted(rec, reverse=True)[:8]: print('  %.0f min %s %s %s %s' % (x[0] / 60, *x[1:]))
if len(sys.argv) > 2:
    for a, b, s in (('2026-12-15T16:20', '2026-12-15T16:58', '3616ea71'),):
        a, b = T(a + ':00Z'), T(b + ':00Z')
        al = [x for x in spw if x['sess'] == s and T(x['start']) < b and T(x['end']) > a]
        print('window', I(a), I(b), 'agents', len(al), dict(collections.Counter(x['role'] for x in al)))
        for x in sorted(al, key=lambda x: -x['minutes'])[:4]:
            print('   %s %.0f min %s..%s calls %d %s | %s' % (x['role'], x['minutes'], I(T(x['start'])), I(T(x['end'])), x['calls'], x['model_ran'], x['description'][:90]))
