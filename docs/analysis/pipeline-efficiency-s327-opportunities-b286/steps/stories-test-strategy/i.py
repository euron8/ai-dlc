import json, glob, os, sys
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
f=glob.glob(P+'3616ea71*.jsonl')[0]
def win(a,b,show=False):
    n=0;out=[]
    for l in open(f):
        d=json.loads(l); ts=d.get('timestamp','')
        if not (a<ts<b): continue
        c=(d.get('message') or {}).get('content')
        if d.get('type')=='assistant' and isinstance(c,list):
            for x in c:
                if x.get('type')=='tool_use': n+=1; out.append((ts[5:19],'USE',x['name'],json.dumps(x['input'])[:130]))
                elif x.get('type')=='text' and x['text'].strip(): out.append((ts[5:19],'TXT',x['text'][:200].replace('\n',' '),''))
    print(a,'->',b,'tool_use',n)
    if show:
        for o in out[-show:]: print(*o)
win('2026-12-17T02:21','2026-12-18T04:32')
win('2026-12-18T04:42','2026-12-18T19:19')
win('2026-12-18T20:23','2026-12-20T22:21')
win('2026-12-17T02:14','2026-12-17T02:21')  # control, non-zero expected
win('2026-12-21T04:55','2026-12-21T16:36',14)
