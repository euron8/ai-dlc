import json, sys, glob, os
# usage: lead.py <sess prefix> <startZ> <endZ> [maxchars]
pre, a, b = sys.argv[1], sys.argv[2], sys.argv[3]
mx = int(sys.argv[4]) if len(sys.argv) > 4 else 400
base = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
f = [x for x in glob.glob(base + pre + '*.jsonl')]
for fn in f:
    for l in open(fn):
        try: d = json.loads(l)
        except: continue
        ts = d.get('timestamp', '')
        if not (a <= ts <= b): continue
        m = d.get('message', {})
        c = m.get('content')
        role = m.get('role') or d.get('type')
        if isinstance(c, str):
            print(ts[11:19], role, 'TEXT', c[:mx].replace('\n', ' '))
            continue
        if not isinstance(c, list): continue
        for x in c:
            t = x.get('type')
            if t == 'text':
                print(ts[11:19], role, 'TEXT', x['text'][:mx].replace('\n', ' '))
            elif t == 'tool_use':
                inp = x['input']
                s = inp.get('command') or inp.get('description') or inp.get('file_path') or json.dumps(inp)
                print(ts[11:19], 'USE', x['name'], str(s)[:mx].replace('\n', ' '))
            elif t == 'tool_result':
                cc = x.get('content')
                if isinstance(cc, list): cc = ' '.join(y.get('text', '') for y in cc if isinstance(y, dict))
                print(ts[11:19], 'RES', str(cc)[:mx].replace('\n', ' '))
