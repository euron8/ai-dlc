import json,glob,os,collections
B='/Users/n8/git/graph/_bmad-output/gate-run/'
fs=sorted(f for f in glob.glob(B+'*.json') if any(os.path.basename(f).startswith(p) for p in('planning-','story-','sprint-review-','retro-','bug-')) and os.path.basename(f)>='a' )
fs=[f for f in fs if os.path.basename(f).split('-')[1][:8]>='20261101']
print(len(fs))
for f in fs:
    d=json.load(open(f))
    r=d.get('results',{})
    c=collections.Counter((v.get('status') if isinstance(v,dict) else str(v))[:10] for v in r.values())
    print(os.path.basename(f),{k:v for k,v in d.items() if not isinstance(v,(dict,list))} if False else '',dict(c))
    bad={k:(v.get('status'),str(v.get('message',v))[:90]) for k,v in r.items() if isinstance(v,dict) and v.get('status') in('FAIL',)}
    if bad: print('   FAIL',bad)
d=json.load(open(fs[-1])); print(json.dumps(d)[:700])
