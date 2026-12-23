import json,glob,os,collections
H=collections.defaultdict(collections.Counter)
n=collections.Counter()
for f in glob.glob(os.path.expanduser('~/.claude/projects/*/*.jsonl')):
    proj=f.split('/')[-2][-12:]
    for l in open(f):
        if '"timestamp"' not in l: continue
        y=json.loads(l)
        t=y.get('timestamp') or ''
        if not('2026-12-12T19'<=t<'2026-12-23T06'): continue
        o=y.get('origin');o=o.get('kind') if isinstance(o,dict) else o
        if y.get('type')=='user':
            if o=='human': H[t[:10]][proj]+=1
            c=(y.get('message') or {}).get('content')
            if isinstance(c,str) and not y.get('isMeta') and o is None and not c.startswith(('<','[','Another','This session','Caveat')): n[(proj,t[:10])]+=1
for d in sorted(H): print(d,dict(H[d]))
print('originless typed', sorted(n.items())[:40])
