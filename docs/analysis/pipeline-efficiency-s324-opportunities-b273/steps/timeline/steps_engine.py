import sys, json, re, datetime as dt, collections
# usage: steps_engine.py OUT_DIR engine-timeline.txt
out, et = sys.argv[1], sys.argv[2]
def p(t): return dt.datetime.fromisoformat(t.replace('Z', '+00:00'))
segs = [json.loads(l) for l in open(out + '/segs.jsonl')]
eng = [(p('2026-11-21T01:17:05Z'), '0.1195.0')]
for l in open(et):
    if l.startswith('#'): continue
    m = re.match(r'(\S+) (\S+) (\S+)', l)
    t = p(m[1]).astimezone(dt.timezone.utc)
    if m[3] != '0.1195.0': eng.append((t, m[3]))
eng.sort()
def ev(t):
    r = '<0.1195'
    for a, b in eng:
        if a <= t: r = b
    return r
def base(st):
    m = re.match(r'gate-validation\[(.*)\]', st)
    return m[1] if m else st
s = [x for x in segs if x['sprint'] == 324 and x['kind'] == 'lead' and x['step'] != 'pre-step']
tab = collections.defaultdict(lambda: collections.defaultdict(float)); rng = {}; nseg = collections.Counter()
for x in s:
    a, b = p(x['first']), p(x['last'])
    pts = [a] + [t for t, _ in eng if a < t < b] + [b]
    tot = (b - a).total_seconds() or 1
    for i in range(len(pts) - 1):
        w = (pts[i + 1] - pts[i]).total_seconds() / tot
        tab[base(x['step'])][ev(pts[i])] += x['active'] * w / 3600
    st = base(x['step']); nseg[st] += 1
    r = rng.get(st, [a, b]); rng[st] = [min(r[0], a), max(r[1], b)]
for st, d in sorted(tab.items(), key=lambda kv: rng[kv[0]][0]):
    tot = sum(d.values())
    print(st.ljust(24), rng[st][0].strftime('%m-%d %H:%M'), rng[st][1].strftime('%m-%d %H:%M'), 'segs', nseg[st],
          'lead-active %.1fh' % tot, ', '.join('%s:%.0f%%' % (k, v / tot * 100) for k, v in sorted(d.items())))
print('TOTAL non-pre-step lead active h %.2f' % (sum(sum(d.values()) for d in tab.values())))
