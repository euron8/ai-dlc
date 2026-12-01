import json,sys,re
sys.path.insert(0,sys.argv[1]); S0=sys.argv[1]
S=sys.argv[1]
sys.stdout=open(S+'/fin.txt','w')
sys.argv[1]=S+'/lines.json'; import an
d=json.load(open(S+'/lines.json'));L=d['lines']
tot=[(t,h,ct) for t,h,ct in L if an.TD.search(t)]
print('class2 population (lines with ~dated token):',len(tot))
r=[(t,h,ct,an.fires2(t,ct)) for t,h,ct in tot]
r=[x for x in r if x[3]]
print('raw fires',len(r))
capped=[x for x in r if any(f[2]<=43200 for f in x[3])]
print('with 12h cap',len(capped))
for t,h,ct,f in capped: print(h[:8],f,t[:400])
# non-firing members' max lead
import statistics
print('non-firing leads (min):',sorted(round(max(x[2] for x in an.fires2(t,ct))/60) if an.fires2(t,ct) else None or 0 for t,h,ct in tot)[:25])
# controls
print('CTL ~dated future fires:',bool(an.fires2('x ~2026-10-26T07:50Z',1793000000-0)), 'neg ~past fires:',bool(an.fires2('x ~2026-10-26T07:50Z',1793000000+10**7)))
# class1 ambiguous wide contexts
r1=json.load(open(S+'/c1n.json'))
for i in (0,1,2,6,7,8,29,30,31,32):
    t,h,ct,f=r1[i]; m=f[0][1]
    print(i,h[:8],f[0],'|',t[max(0,m-220):m+120].replace('\n',' '))
