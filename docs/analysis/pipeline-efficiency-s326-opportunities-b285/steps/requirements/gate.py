import json,glob,os,re,collections
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
wins={'e201e5fc':('2026-12-01T05:46','2026-12-01T06:36'),'bb2caaf5':('2026-12-01T07:13','2026-12-01T07:30'),'2613b5ec':('2026-12-01T12:35','2026-12-01T12:49'),'21a8328e':('2026-12-01T21:49','2026-12-02T02:45'),'6f6d316f':('2026-12-02T08:24','2026-12-02T09:06')}
pat=re.compile(r'gate-validation|gate-run|gate-adjud|verdict\.sh|validate-gate|gate-log|run-gate')
c=collections.Counter(); ex=[]
for s,(lo,hi) in wins.items():
    f=glob.glob(P+s+'*.jsonl')[0]
    for l in open(f):
        o=json.loads(l); ts=(o.get('timestamp') or '')[:16]
        if not(lo<=ts<=hi): continue
        cc=(o.get('message') or {}).get('content')
        if not isinstance(cc,list): continue
        for b in cc:
            if isinstance(b,dict) and b.get('type')=='tool_use':
                c['calls']+=1
                inp=json.dumps(b['input'])
                if pat.search(inp):
                    c['hit']+=1
                    if len(ex)<14: ex.append((ts,b['name'],pat.search(inp).group(0),inp[:150]))
                if 'requirements-bookkeeping' in inp: c['bookkeeping']+=1
                if 'wait-for-deliverable' in inp: c['wait']+=1
print(c)
for e in ex: print(e)
