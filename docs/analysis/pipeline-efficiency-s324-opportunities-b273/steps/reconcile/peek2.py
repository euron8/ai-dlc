import json, glob
p = glob.glob('/Users/n8/.claude/projects/-Users-n8-git-graph/64926214*.jsonl')[0]
for l in open(p, errors='replace'):
    r = json.loads(l); t = r.get('timestamp') or ''
    if t.startswith('2026-11-20T01:04:35'):
        for x in (r.get('message') or {}).get('content') or []:
            if isinstance(x, dict) and x.get('type') == 'tool_use':
                s = str((x.get('input') or {}).get('command') or '')
                import re
                print(len(s), [m.group(0) for m in re.finditer(r'--set\s+\S+\s+\S+', s)][:5], 'heredoc' if '<<' in s else '')
                print(s[-300:].replace('\n', ' | '))
