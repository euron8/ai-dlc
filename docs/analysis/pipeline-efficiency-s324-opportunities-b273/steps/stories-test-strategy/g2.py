import json, glob, os, re, sys, collections
base = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
rx = re.compile(sys.argv[1]); a, b = sys.argv[2], sys.argv[3]; mx = int(sys.argv[4]) if len(sys.argv) > 4 else 160
uses = {}; res = {}; order = []
for fn in glob.glob(base + '*.jsonl'):
    for l in open(fn):
        try: d = json.loads(l)
        except: continue
        t = d.get('timestamp', '')
        if not (a <= t <= b): continue
        c = d.get('message', {}).get('content')
        if not isinstance(c, list): continue
        for x in c:
            if x.get('type') == 'tool_use':
                s = x['input'].get('command') or json.dumps(x['input'])
                uses[x['id']] = (t, x['name'], str(s)); order.append(x['id'])
            elif x.get('type') == 'tool_result':
                cc = x.get('content')
                if isinstance(cc, list): cc = ' '.join(y.get('text', '') for y in cc if isinstance(y, dict))
                res[x['tool_use_id']] = (t, bool(x.get('is_error')), str(cc))
n = 0; ne = 0
for i in sorted(order, key=lambda i: uses[i][0]):
    t, nm, s = uses[i]
    if nm == 'Bash' and rx.search(s) and i in res:
        n += 1
        r = res[i]
        ne += r[1]
        print(t[5:19], ('ERR ' if r[1] else '') + s[:mx].replace('\n', ' '), '=>', r[2][:mx].replace('\n', ' '))
print('executed', n, 'is_error', ne)
