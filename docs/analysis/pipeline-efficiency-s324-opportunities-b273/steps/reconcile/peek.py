import json, glob, sys
sess, a, b = sys.argv[1], sys.argv[2], sys.argv[3]
p = glob.glob('/Users/n8/.claude/projects/-Users-n8-git-graph/' + sess + '*.jsonl')[0]
for l in open(p, errors='replace'):
    try: r = json.loads(l)
    except Exception: continue
    t = r.get('timestamp') or ''
    if not (a <= t <= b): continue
    m = r.get('message') or {}
    c = m.get('content')
    if r.get('type') == 'assistant' and isinstance(c, list):
        for x in c:
            if isinstance(x, dict) and x.get('type') == 'tool_use':
                i = x.get('input') or {}
                s = str(i.get('command') or i.get('file_path') or i.get('description') or '')
                if 'current_step' in s or 'step' in s.lower() or x.get('name') in ('Edit', 'Write'):
                    print(t[11:23], x.get('name'), s[:240].replace('\n', ' | '))
