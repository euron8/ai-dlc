import json,sys,datetime
f=sys.argv[1]; wins=sys.argv[2:]
def p(s): return datetime.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
ts=[]
for l in open(f):
    d=json.loads(l); t=d.get('timestamp')
    if t and d.get('type') in('assistant','user'): ts.append(p(t))
ts.sort()
def act(a,b):
    a,b=p(a),p(b); s=0; prev=None
    for t in ts:
        if t<a or t>b: continue
        if prev is not None and t-prev<=300: s+=t-prev
        prev=t
    return s
tot=0
for w in wins:
    name,a,b=w.split(',')
    x=act(a,b); tot+=x; print(name.ljust(34),a[11:16],b[11:16],'wall %4.0f min'%((p(b)-p(a))/60),'active %4.0f min'%(x/60))
print('sum active min',round(tot/60))
