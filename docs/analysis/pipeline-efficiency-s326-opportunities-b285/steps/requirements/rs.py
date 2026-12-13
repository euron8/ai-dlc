import json,glob,os
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/spawns.jsonl'
u=None
for l in open(O):
    x=json.loads(l)
    if x['sprint']==325 and 'Render-single' in x['description']: u=x['unit']
print(u)
fs=glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/21a8328e*/subagents/*%s*.jsonl'%u.replace('agent-','')))
print(fs)
for l in open(fs[0]):
    o=json.loads(l); ts=o.get('timestamp')
    c=(o.get('message') or {}).get('content')
    d=''
    if isinstance(c,list):
        for b in c:
            if b.get('type')=='tool_use': d='USE '+b['name']+' '+json.dumps(b['input'])[:120]
            elif b.get('type')=='tool_result': d='RES'
            elif b.get('type')=='text': d='TXT'
    print(ts[11:19] if ts else '',o.get('type'),d)
