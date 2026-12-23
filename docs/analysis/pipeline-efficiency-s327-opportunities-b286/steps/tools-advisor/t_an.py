import json, collections, os, re, datetime as dt
D = os.path.dirname(os.path.abspath(__file__))
C = [json.loads(l) for l in open(D + '/calls.jsonl')]
C = [c for c in C if c['e'] and c['name'] not in ('advisor', 'mcp__advisor__consult')]
def t(x): return dt.datetime.fromtimestamp(x, dt.timezone.utc).strftime('%d %H:%M')
def script(cmd):
    m = re.findall(r'(?:^|[\s/;&|(])([A-Za-z0-9_.-]+\.(?:sh|py))\b', cmd)
    m = [x for x in m if x not in ('activate',)]
    if re.search(r'\bgit\b[^\n;&|]*\bpush\b', cmd): return 'git push'
    if re.search(r'\bgit\b[^\n;&|]*\bcommit\b', cmd): return 'git commit'
    if m: return m[0]
    w = re.sub(r'^(cd \S+\s*(&&|;|\n)\s*)+', '', cmd.strip()).split()
    return 'raw:' + (w[0] if w else '?')
for side in (True, False):
    rows = [c for c in C if c['lead'] == side]
    print('=== ', 'LEAD' if side else 'SUB', 'calls', len(rows), 'hours', round(sum(c['e'] - c['s'] for c in rows) / 3600, 2))
    bt = collections.defaultdict(lambda: [0, 0.0])
    for c in rows:
        r = bt[c['name']]; r[0] += 1; r[1] += c['e'] - c['s']
    print('by tool', [(k, v[0], round(v[1])) for k, v in sorted(bt.items(), key=lambda x: -x[1][1])[:9]])
    bs = collections.defaultdict(lambda: [0, 0.0, 0.0, 0])
    for c in rows:
        if c['name'] != 'Bash': continue
        r = bs[script(c['cmd'])]; d = c['e'] - c['s']; r[0] += 1; r[1] += d; r[2] = max(r[2], d); r[3] += bool(c['err'])
    print('script n sec max err -- by sec')
    for k, v in sorted(bs.items(), key=lambda x: -x[1][1])[:30]:
        print(' %-45s %5d %7.0f %5.0f %4d' % (k, v[0], v[1], v[2], v[3]))
    print('by count', [(k, v[0]) for k, v in sorted(bs.items(), key=lambda x: -x[1][0])[:30]])
# >120 s calls
long = [c for c in C if c['e'] - c['s'] > 120 and c['name'] not in ('AskUserQuestion',)]
g = collections.defaultdict(lambda: [0, 0.0])
for c in long:
    k = (('lead' if c['lead'] else c['seat']), c['name'], script(c['cmd']) if c['name'] == 'Bash' else '')
    g[k][0] += 1; g[k][1] += c['e'] - c['s']
print('>120s calls', len(long), 'hours', round(sum(c['e'] - c['s'] for c in long) / 3600, 2))
for k, v in sorted(g.items(), key=lambda x: -x[1][1])[:30]:
    print(' ', k, v[0], round(v[1]))
with open(D + '/long.txt', 'w') as f:
    for c in sorted(long, key=lambda c: -(c['e'] - c['s'])):
        f.write('%s %s %s %s %ds err=%s bg=%s | %s\n' % (t(c['s']), c['unit'][:8], 'lead' if c['lead'] else c['seat'], c['name'], c['e'] - c['s'], c['err'], c['bg'], (c['cmd'] or c['fp'])[:200].replace('\n', ' ')))
# identical command repeats within 30 min in the same session tree
reps = collections.defaultdict(list)
for c in C:
    if c['name'] == 'Bash' and script(c['cmd']).endswith(('.sh', '.py')):
        reps[(script(c['cmd']), c['cmd'])].append(c)
ag = collections.defaultdict(lambda: [0, 0.0])
for (s, cmd), l in reps.items():
    l.sort(key=lambda c: c['s'])
    for a, b in zip(l, l[1:]):
        if b['s'] - a['s'] < 1800 and a['unit'] == b['unit']:
            ag[s][0] += 1; ag[s][1] += b['e'] - b['s']
print('same-unit identical-command repeats within 30 min (n, s):', [(k, v[0], round(v[1])) for k, v in sorted(ag.items(), key=lambda x: -x[1][1])[:12]])
