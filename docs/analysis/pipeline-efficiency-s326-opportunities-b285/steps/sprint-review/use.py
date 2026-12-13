import json,sys
f,t0,t1=sys.argv[1:4]
for pat in ('pipeline_infra_exclusion','PI-S169-9','Merge-Order','sprint-review-domain'):
    n=0;nc=0
    for l in open(f):
        d=json.loads(l); ts=d.get('timestamp','')
        if not(t0<=ts<=t1) or d.get('type')!='assistant': continue
        s=json.dumps(d['message'].get('content'))
        if pat in s: n+=1
    print(pat,n)
