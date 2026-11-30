import json, sys, glob, os
pre, a, b = sys.argv[1], sys.argv[2], sys.argv[3]
mx = int(sys.argv[4]) if len(sys.argv) > 4 else 300
base = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
for fn in glob.glob(base + pre + '*.jsonl'):
    for l in open(fn):
        try: d = json.loads(l)
        except: continue
        ts = d.get('timestamp', '')
        if not (a <= ts <= b): continue
        if d.get('type') != 'user' or d.get('isSidechain'): continue
        c = d.get('message', {}).get('content')
        if isinstance(c, list):
            c = ' '.join(x.get('text', '') for x in c if isinstance(x, dict) and x.get('type') == 'text')
        if not isinstance(c, str) or not c.strip(): continue
        if c.startswith('<task-notification') or c.startswith('<system-reminder') or 'tool_use_id' in c[:60]: continue
        print(ts[5:19], c[:mx].replace('\n', ' '))
