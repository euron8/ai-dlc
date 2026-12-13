import json,glob,os,collections
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
wins={'e201e5fc':('2026-12-01T05:46','2026-12-01T06:36'),'bb2caaf5':('2026-12-01T07:13','2026-12-01T07:30'),'2613b5ec':('2026-12-01T12:35','2026-12-01T12:49'),'21a8328e':('2026-12-01T21:49','2026-12-02T02:45'),'6f6d316f':('2026-12-02T08:24','2026-12-02T09:06')}
c=collections.Counter()
for s,(lo,hi) in wins.items():
    f=glob.glob(P+s+'*.jsonl')[0]
    for l in open(f):
        o=json.loads(l); ts=(o.get('timestamp') or '')[:16]
        if not(lo<=ts<=hi): continue
        cc=(o.get('message') or {}).get('content')
        if not isinstance(cc,list): continue
        for b in cc:
            if isinstance(b,dict) and b.get('type')=='tool_use' and b['name']=='Read':
                p=b['input'].get('file_path','')
                for k in ('steps/requirements.md','research-requirements.md','steps/discovery.md','_gate-procedures.md','gate-validation.md','steps/architecture.md','steps-domain/'):
                    if k in p: c[k]+=1
print(c)
