import json,sys
f=sys.argv[1]
for l in open(f):
    try:o=json.loads(l)
    except: continue
    ts=o.get('timestamp') or ''
    if o.get('type')!='assistant': continue
    if not ('2026-11-23T02:55'<=ts<='2026-11-23T03:03' or '2026-11-23T12:30'<=ts<='2026-11-23T12:37'): continue
    c=(o.get('message') or {}).get('content')
    if not isinstance(c,list): continue
    for b in c:
        if b.get('type')=='text' and len(b['text'])>200:
            print(ts[11:19],len(b['text']),b['text'][:260].replace('\n',' '))
