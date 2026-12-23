import json,glob,os,re,sys
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
W=[('fb59fa3a','12-13T17:08','12-13T17:28'),('4eb4a9a3','12-15T11:45','12-15T13:05'),('3616ea71','12-15T17:45','12-15T18:35'),
('3616ea71','12-16T00:00','12-16T00:55'),('3616ea71','12-18T19:00','12-18T19:55'),('3616ea71','12-20T22:40','12-20T23:00')]
rx=re.compile(r'refus|REFUS|defect|bug|wedge|blocked|deny|denied|workaround|cannot|re-run|redo|push.?candidate|PC-S327')
with open(os.path.dirname(os.path.abspath(__file__))+'/txt.out','w') as o:
    for s,a,b in W:
        o.write(f'== {s} {a} {b}\n')
        for l in open(glob.glob(P+s+'*.jsonl')[0]):
            try:r=json.loads(l)
            except:continue
            t=r.get('timestamp','')
            if not(a<=t[5:16]<=b) or r.get('type')!='assistant':continue
            for x in r['message'].get('content') or []:
                if x.get('type')=='text' and rx.search(x['text']): o.write(t[11:19]+' '+x['text'][:170].replace('\n',' ')+'\n')
