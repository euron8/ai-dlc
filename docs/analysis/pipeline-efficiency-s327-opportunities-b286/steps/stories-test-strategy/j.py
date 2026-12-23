import json,glob,os
f=glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/3616ea71*.jsonl'))[0]
for l in open(f):
    d=json.loads(l);ts=d.get('timestamp','')
    if not('2026-12-21T04:40'<ts<'2026-12-21T16:50'): continue
    c=(d.get('message') or {}).get('content')
    if d.get('type')=='assistant' and isinstance(c,list):
        for x in c:
            if x.get('type')=='text' and x['text'].strip() and ('handoff' in x['text'].lower() or 'blocked' in x['text'].lower()): print(ts[5:19],x['text'][:700].replace('\n',' '));print('---')
