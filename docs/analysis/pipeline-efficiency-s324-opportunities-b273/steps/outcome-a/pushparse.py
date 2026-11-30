import re, os, sys, datetime, collections, statistics
D = sys.argv[1]
files = [l.strip() for l in open(D + '/pushfiles.txt') if l.strip()]
rows = []
keypat = re.compile(r'read-set keys: (\d+) of (\d+) fixture\(s\) run')
el = re.compile(r'step elapsed (\d+)s')
done = re.compile(r'^\s+done (\d+)/(\d+)\s')
for f in files:
    t = open(f, errors='replace').read()
    lines = t.split('\n')
    m = keypat.search(t)
    if not m:
        continue
    run, tot = int(m.group(1)), int(m.group(2))
    steps = [int(x) for x in el.findall(t)]
    dn = [int(done.match(l).group(2)) for l in lines if done.match(l)]
    ndone = len(dn)
    green = 'all gates green' in t
    mt = datetime.datetime.fromtimestamp(os.path.getmtime(f), datetime.timezone.utc).strftime('%Y-%m-%dT%H:%MZ')
    rows.append((mt, os.path.basename(os.path.dirname(os.path.dirname(f)))[:8], os.path.basename(f), tot, run, ndone, sum(steps), max(steps) if steps else 0, green))
rows.sort()
w = open(D + '/pushrows.tsv', 'w')
w.write('mtime_utc\tsession\tfile\ttotal\trun\tdone_lines\tsum_step_elapsed_s\tmax_step_s\tgreen\n')
for r in rows:
    w.write('\t'.join(map(str, r)) + '\n')
w.close()
print(len(rows), 'push outputs with a read-set line of', len(files), 'files')
by = collections.defaultdict(list)
for r in rows:
    by[r[3]].append(r)
for tot in sorted(by):
    rs = by[tot]
    print('of', tot, 'n', len(rs), 'first', rs[0][0], 'last', rs[-1][0],
          'run median', statistics.median(x[4] for x in rs), 'done median', statistics.median(x[5] for x in rs),
          'elapsed median', statistics.median(x[6] for x in rs), 'mean', round(sum(x[6] for x in rs) / len(rs)), 'green', sum(1 for x in rs if x[8]))
