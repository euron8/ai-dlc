import json, sys, glob, os, re
# usage: tr.py <unit or sess> <regex> [maxchars]  -- list executed tool_use matching regex with ts and result pairing
unit, rx = sys.argv[1], re.compile(sys.argv[2]); mx = int(sys.argv[3]) if len(sys.argv) > 3 else 200
base = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
fs = glob.glob(base + '*/subagents/' + unit + '.jsonl') + glob.glob(base + unit + '*.jsonl')
uses = {}; res = {}
order = []
for fn in fs:
    for l in open(fn):
        try: d = json.loads(l)
        except: continue
        c = d.get('message', {}).get('content')
        if not isinstance(c, list): continue
        for x in c:
            if x.get('type') == 'tool_use':
                s = x['input'].get('command') or json.dumps(x['input'])
                uses[x['id']] = (d.get('timestamp', ''), x['name'], str(s))
                order.append(x['id'])
            elif x.get('type') == 'tool_result':
                cc = x.get('content')
                if isinstance(cc, list): cc = ' '.join(y.get('text', '') for y in cc if isinstance(y, dict))
                res[x['tool_use_id']] = (d.get('timestamp', ''), bool(x.get('is_error')), str(cc))
n = 0
for i in order:
    ts, nm, s = uses[i]
    if rx.search(s):
        r = res.get(i)
        n += 1
        print(ts[11:19], nm, s[:mx].replace('\n', ' '), '=>', (r[0][11:19] + (' ERR ' if r[1] else ' ') + r[2][:mx].replace('\n', ' ')) if r else 'NO RESULT')
print('matches', n, 'of', len(order), 'tool calls in', len(fs), 'files')
