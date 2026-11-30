import json, os, glob, re, sys, datetime, collections, statistics
P = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
files = glob.glob(P + '/*.jsonl') + glob.glob(P + '/*/subagents/*.jsonl')
def ts(s):
    return datetime.datetime.fromisoformat(s.replace('Z', '+00:00'))
rows = []
nf = 0
for f in files:
    uses = {}
    try:
        fh = open(f, errors='replace')
    except Exception:
        continue
    with fh:
        for line in fh:
            if 'git push' not in line and 'tool_use_id' not in line:
                continue
            try:
                r = json.loads(line)
            except Exception:
                continue
            m = r.get('message') or {}
            c = m.get('content')
            if not isinstance(c, list):
                continue
            for b in c:
                if not isinstance(b, dict):
                    continue
                if b.get('type') == 'tool_use' and b.get('name') == 'Bash':
                    cmd = (b.get('input') or {}).get('command', '')
                    if re.search(r'(^|[;&|(\s])git( -C \S+)? push\b', cmd):
                        uses[b['id']] = (r.get('timestamp'), cmd[:200], bool((b.get('input') or {}).get('run_in_background')))
                elif b.get('type') == 'tool_result' and b.get('tool_use_id') in uses:
                    t0, cmd, bg = uses.pop(b['tool_use_id'])
                    err = bool(b.get('is_error'))
                    cont = b.get('content')
                    txt = cont if isinstance(cont, str) else json.dumps(cont)
                    t1 = r.get('timestamp')
                    try:
                        dur = (ts(t1) - ts(t0)).total_seconds()
                    except Exception:
                        dur = None
                    rows.append((t0, os.path.relpath(f, P)[:44], bg, err, dur, 'all gates green' in txt, 'read-set keys' in txt, 'SKIPPED' in txt, cmd.replace('\n', ' ')[:90]))
rows.sort(key=lambda r: str(r[0]))
with open(sys.argv[1] + '/pushcalls.tsv', 'w') as o:
    for r in rows:
        o.write('\t'.join(map(str, r)) + '\n')
print(len(files), 'files', len(rows), 'git push calls with a result')
