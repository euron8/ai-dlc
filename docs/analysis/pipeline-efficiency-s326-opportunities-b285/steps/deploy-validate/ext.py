import json,sys,collections
f,t0,t1=sys.argv[1:4]
c=collections.Counter()
for l in open(f):
    try:d=json.loads(l)
    except: continue
    ts=d.get('timestamp','')
    if not(t0<=ts[:16]<=t1):continue
    m=d.get('message') or {};cc=m.get('content')
    if not isinstance(cc,list):continue
    for b in cc:
        if isinstance(b,dict) and b.get('type')=='tool_use':
            s=json.dumps(b['input'])
            for k in ('deploy-validate-domain','deploy-validate-fix-forward','deploy-validate-push','manual-operator-ac-domain','deploy-validate.md'):
                if k in s: c[(b['name'],k)]+=1
for k,v in sorted(c.items()): print(v,k)
