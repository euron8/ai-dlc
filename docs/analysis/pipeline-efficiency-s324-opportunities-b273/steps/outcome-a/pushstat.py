import sys, statistics
D = sys.argv[1]
rows = []
for l in open(D + '/pushcalls.tsv'):
    p = l.rstrip('\n').split('\t')
    if len(p) < 9: continue
    t0, f, bg, err, dur, green, rs, sk, cmd = p[:9]
    rows.append((t0, f, bg == 'True', err == 'True', None if dur == 'None' else float(dur), green == 'True', rs == 'True', sk == 'True', cmd))
wins = [('s322 (2026-11-08T20:32Z..11-12T13:45Z)', '2026-11-08T20:32', '2026-11-12T13:45'),
        ('s323 (2026-11-12T13:45Z..11-20T04:17Z)', '2026-11-12T13:45', '2026-11-20T04:17'),
        ('s324 before 0.1221.0 in graph (..11-22T04:40Z)', '2026-11-20T04:17', '2026-11-22T04:40'),
        ('s324 after 0.1221.0 in graph (11-22T04:40Z..)', '2026-11-22T04:40', '2026-11-29T22:00'),
        ('s324 whole', '2026-11-20T04:17', '2026-11-29T22:00')]
def q(v, x):
    v = sorted(v)
    return v[min(len(v) - 1, int(x * len(v)))] if v else None
for name, a, b in wins:
    w = [r for r in rows if a <= r[0][:16] < b]
    fg = [r for r in w if not r[2]]
    gated = [r for r in w if r[6]]
    gd = [r.__getitem__(4) for r in gated if r[4] is not None]
    allf = [r[4] for r in fg if r[4] is not None]
    print(name, '| push calls', len(w), 'foreground', len(fg), 'background', len(w) - len(fg), 'is_error', sum(1 for r in w if r[3]),
          '| results naming read-set keys (gate output inline)', len(gated), 'green', sum(1 for r in w if r[5]),
          '| foreground call dur s: n', len(allf), 'median', q(allf, .5), 'mean', round(sum(allf) / len(allf)) if allf else None, 'p90', q(allf, .9), 'sum h', round(sum(allf) / 3600, 2),
          '| gated dur: n', len(gd), 'median', q(gd, .5), 'mean', round(sum(gd) / len(gd)) if gd else None)
# control: an impossible command token
print('control: rows whose cmd contains ZZNOPE-8f3a1q =', sum(1 for r in rows if 'ZZNOPE-8f3a1q' in r[8]))
print('control: rows whose cmd contains git push =', sum(1 for r in rows if 'git' in r[8] and 'push' in r[8]))
