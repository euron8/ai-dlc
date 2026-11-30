import json, sys, os, glob, re, collections
P = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
# which files: lead jsonl + subagents
files = glob.glob(P + '/*.jsonl') + glob.glob(P + '/*/subagents/*.jsonl')
pat = re.compile(r'read-set keys: (\d+) of (\d+)')
n = 0
rows = []
for f in files:
    try:
        fh = open(f, errors='replace')
    except Exception:
        continue
    for i, line in enumerate(fh, 1):
        if 'read-set keys' not in line:
            continue
        try:
            r = json.loads(line)
        except Exception:
            continue
        ts = r.get('timestamp', '')
        s = json.dumps(r.get('message', r))
        m = pat.search(s.replace('\\n', ' '))
        if m:
            rows.append((ts, os.path.relpath(f, P), i, m.group(1), m.group(2)))
rows.sort()
print(len(files), 'files', len(rows), 'rows')
c = collections.Counter()
for ts, f, i, a, b in rows:
    c[(ts[:10], b)] += 1
for k in sorted(c):
    print(k, c[k])
# dump examples
out = os.path.join(sys.argv[1], 'push-rows.tsv')
with open(out, 'w') as o:
    for r in rows:
        o.write('\t'.join(map(str, r)) + '\n')
