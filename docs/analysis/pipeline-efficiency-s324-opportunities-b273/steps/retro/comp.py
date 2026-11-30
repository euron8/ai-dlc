import sys,json,glob,os
for sess,t0,t1 in (('666051b8','2026-11-29T18:38:46','2026-11-29T22:05'),('64926214','2026-11-20T01:36:11','2026-11-20T04:18'),('e444bf13','2026-11-12T09:21:52','2026-11-12T13:50'),('df56108b','2026-11-08T18:42:35','2026-11-08T20:33')):
    f=glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/'+sess+'*.jsonl'))[0]
    n=[]
    for l in open(f):
        try:d=json.loads(l)
        except: continue
        ts=d.get('timestamp','')
        if t0<=ts<=t1 and d.get('type')=='system' and d.get('subtype')=='compact_boundary': n.append(ts[11:19])
    print(sess,'compact_boundary in window',len(n),n)
