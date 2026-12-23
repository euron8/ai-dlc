"""dump.py SESS8 FROM TO [N]: records of a lead transcript between two UTC stamps (MM-DDTHH:MM), briefly."""
import sys, json, glob, os
ROOT = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
p = glob.glob(ROOT + '/' + sys.argv[1] + '*.jsonl')[0]
a, b = '2026-' + sys.argv[2], '2026-' + sys.argv[3]
out = []
for l in open(p, errors='replace'):
    try: r = json.loads(l)
    except Exception: continue
    t = r.get('timestamp') or ''
    if not (a <= t <= b): continue
    ty = r.get('type'); m = r.get('message') or {}; c = m.get('content'); s = ''
    if ty == 'attachment':
        x = r.get('attachment') or {}; s = '%s %s' % (x.get('type'), str(x.get('prompt') or x.get('content') or '')[:150])
    elif ty == 'queue-operation': s = '%s %s' % (r.get('operation'), str(r.get('content'))[:150])
    elif ty == 'system': s = '%s %s' % (r.get('subtype'), str(r.get('content'))[:150])
    elif isinstance(c, str): s = c[:300]
    elif isinstance(c, list):
        o = []
        for x in c:
            if x.get('type') == 'text': o.append('text:' + x['text'][:300])
            elif x.get('type') == 'tool_use': o.append('USE %s %s' % (x['name'], json.dumps(x.get('input'))[:220]))
            elif x.get('type') == 'tool_result': o.append('RES %s' % str(x.get('content'))[:200])
        s = ' | '.join(o)
    if s: out.append('%s %s %s %s' % (t[5:19], ty, 'CS' if r.get('isCompactSummary') else '', s.replace('\n', ' ')))
for x in out[-int(sys.argv[4]) if len(sys.argv) > 4 else 0:]: print(x)
