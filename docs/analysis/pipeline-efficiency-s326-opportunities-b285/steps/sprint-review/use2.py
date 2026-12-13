import json,sys
f,t0,t1=sys.argv[1:4]
for pat in ('Merge-Order Rule','Canonical Default','Decision-branch execution coverage','Core-path seam non-deferral','Sprint-Overall PR Incremental'):
    n=0
    for l in open(f):
        d=json.loads(l); ts=d.get('timestamp','')
        if not(t0<=ts<=t1): continue
        if pat in l: n+=1
    print(pat,n)
