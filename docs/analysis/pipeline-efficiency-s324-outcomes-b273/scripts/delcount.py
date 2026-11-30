import re, sys, os, datetime
D = sys.argv[1]
dele = set(l.strip() for l in open(D + '/deleted-families.txt') if l.strip())
files = [l.strip() for l in open(D + '/pushfiles.txt') if l.strip()]
done = re.compile(r'^\s+done \d+/\d+\s+\S+\s+(\S+)')
tot = hit = 0
pre = {'pushes': 0, 'dispatched': 0, 'del': 0}
post = {'pushes': 0, 'dispatched': 0, 'del': 0}
ctl = 0
for f in files:
    t = open(f, errors='replace').read()
    m = re.search(r'read-set keys: (\d+) of (\d+)', t)
    if not m: continue
    mt = datetime.datetime.fromtimestamp(os.path.getmtime(f), datetime.timezone.utc).strftime('%Y-%m-%dT%H:%M')
    if mt < '2026-11-20T04:17': continue
    g = pre if mt < '2026-11-22T04:40' else post
    g['pushes'] += 1
    for l in t.split('\n'):
        mm = done.match(l)
        if mm:
            g['dispatched'] += 1
            if mm.group(1) in dele: g['del'] += 1
            if mm.group(1) == 'adversarial-shard-merge': ctl += 1
print('s324 before-cut', pre, '| after-cut', post, '| control name adversarial-shard-merge dispatched (any):', ctl)
