import sys, json
sys.path.insert(0, '.')
import tables as t
rows, usage, units, bucket, spw = t.load(t.ON, t.OO)
pb = {s[:8]: b for s, b in bucket.items()}
for sp in (323, 324):
    for bk in ('ai-dlc-update', 'other'):
        n = d1 = d5 = 0
        for s in spw:
            if s['sprint'] == sp and pb.get(s['sess']) == bk and s['unit'] in units:
                n += 1; d1 += t.usd(units[s['unit']]['tok'], t.P); d5 += t.usd(units[s['unit']]['tok'], t.P5)
        print(sp, bk, 'spawns', n, 'sub $ %.2f / %.2f' % (d1, d5))
