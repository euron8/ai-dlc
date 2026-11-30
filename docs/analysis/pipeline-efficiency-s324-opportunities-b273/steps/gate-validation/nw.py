import json,glob,os,collections,datetime
B='/Users/n8/git/graph/_bmad-output/implementation-artifacts/'
def p(s): return datetime.datetime.strptime(s,'%Y%m%dT%H%M%SZ')
tot=collections.defaultdict(lambda:[0,0.0])
for sp in (321,322,323,324):
    for f in sorted(glob.glob(B+'s%d/gate-adjudication/*.verdict.json'%sp)):
        nm=os.path.basename(f)
        if nm.startswith('implementation-'): continue
        j=json.load(open(f))
        n=j['gate_nonce']; t0=p(n.rsplit('-',1)[1])
        t1=datetime.datetime.strptime(j['generated_at'],'%Y-%m-%dT%H:%M:%SZ')
        m=(t1-t0).total_seconds()/60
        tot[(sp,j['gate_type'])][0]+=1; tot[(sp,j['gate_type'])][1]+=m
        print(sp,n,round(m,1))
print({k:(v[0],round(v[1],1)) for k,v in sorted(tot.items())})
print({sp:round(sum(v[1] for k,v in tot.items() if k[0]==sp),1) for sp in (321,322,323,324)})
