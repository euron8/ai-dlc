import json,glob,os,sys,collections
for sess,t0,t1 in (('686d3690','2026-12-07T22:30:00','2026-12-08T00:30:00'),('822ff83c','2026-12-12T17:40:00','2026-12-12T19:50:00')):
    f=glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')+sess+'*.jsonl')[0]
    n=[]
    for l in open(f):
        try:d=json.loads(l)
        except:continue
        ts=d.get('timestamp','')
        if not(t0<=ts[:19]<=t1):continue
        if d.get('isCompactSummary') or (d.get('type')=='system' and 'compact' in json.dumps(d.get('subtype','')).lower()):
            n.append(ts[11:19])
    print(sess,'compaction markers',n)
