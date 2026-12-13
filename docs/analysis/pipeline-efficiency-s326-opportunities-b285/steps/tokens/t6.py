import json, glob, collections, os
S = '/private/tmp/claude-501/s/585330788598/scratchpad/out/'
P = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
c = collections.Counter(); n = 0
for l in open(S + 'spawns.jsonl'):
    r = json.loads(l)
    if r['sprint'] != 324 or r['role'] not in ('adversary', 'architect', 'pm-escalated'): continue
    g = glob.glob(P + r['sess'] + '*/subagents/' + r['unit'] + '.jsonl')
    if not g: continue
    n += 1
    for line in open(g[0]):
        if '"name":"Skill"' not in line: continue
        try: o = json.loads(line)
        except: continue
        if o.get('type') != 'assistant': continue
        for b in o['message']['content']:
            if b.get('type') == 'tool_use' and b['name'] == 'Skill': c[(r['role'], str(b['input'])[:80])] += 1
print(n, c.most_common(8))
