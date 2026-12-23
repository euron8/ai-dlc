import json,glob,os
a=json.load(open('asks.json'))
x=[x for x in a if x['t'].startswith('2026-12-15T22:43')][0]
print(x['input']['questions'][0]['question'][:400])
for f in glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/3616ea71*.jsonl')):
    n=0
    for l in open(f):
        y=json.loads(l);t=y.get('timestamp') or ''
        m=(y.get('message') or {}).get('content')
        if y.get('type')=='assistant' and '2026-12-15T22:44'<=t<'2026-12-15T22:50' and isinstance(m,list):
            for b in m:
                if b.get('type')=='text' and n<5: print(t[11:19],b['text'][:300]);n+=1
