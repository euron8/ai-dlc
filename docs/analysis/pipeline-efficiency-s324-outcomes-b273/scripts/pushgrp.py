import sys, statistics
D = sys.argv[1]
rows = []
for l in list(open(D + '/pushrows.tsv'))[1:]:
    p = l.rstrip('\n').split('\t')
    rows.append(dict(mt=p[0], sess=p[1], f=p[2], tot=int(p[3]), run=int(p[4]), done=int(p[5]), el=int(p[6]), mx=int(p[7]), green=p[8] == 'True'))
def grp(name, a, b, tots=None):
    w = [r for r in rows if a <= r['mt'] < b and (tots is None or r['tot'] in tots)]
    if not w:
        print(name, 'n 0'); return
    el = [r['el'] for r in w]
    print(f"{name}: n {len(w)} (green {sum(r['green'] for r in w)}); fixtures run median {statistics.median(r['run'] for r in w)} mean {sum(r['run'] for r in w)/len(w):.1f}; "
          f"done-lines median {statistics.median(r['done'] for r in w)}; step-elapsed sum s: median {statistics.median(el)} mean {sum(el)/len(el):.0f} max {max(el)} min {min(el)}; total over pushes {sum(el)} s = {sum(el)/3600:.2f} h; "
          f"longest single step median {statistics.median(r['mx'] for r in w)} s; sessions {len(set(r['sess'] for r in w))}")
    return w
grp('s323 window (11-12T13:45Z..11-20T04:17Z) any N', '2026-11-12T13:45', '2026-11-20T04:17Z')
grp('s324 before 0.1221.0 reached graph (N=241/244)', '2026-11-20T04:17', '2026-11-22T04:40')
grp('s324 after (N=194)', '2026-11-22T04:40', '2026-11-30')
grp('s324 all', '2026-11-20T04:17', '2026-11-30')
print('control: of 999 ->', sum(1 for r in rows if r['tot'] == 999), '; N=194 rows ->', sum(1 for r in rows if r['tot'] == 194), '; N=244 rows ->', sum(1 for r in rows if r['tot'] == 244))
for r in rows:
    if r['mt'] >= '2026-11-20T04:17' and r['tot'] in (241, 244):
        print('  pre-row', r['mt'], r['tot'], 'run', r['run'], 'done', r['done'], 'el', r['el'], 'max', r['mx'], 'green', r['green'])
