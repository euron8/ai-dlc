import sys,collections,json,re
f,t0,t1=sys.argv[1:4]
c=collections.Counter();n=0;ex={}
for l in open(f):
    p=l.rstrip('\n').split('\t')
    if len(p)<7 or not(t0<=p[0]<=t1) or p[2]=='-1':continue
    n+=1
    if p[4]=='1':
        k=re.sub(r'[0-9a-f]{6,}|\d+','N',p[6])[:70]
        c['ERR']+=1; c[k]+=1; ex.setdefault(k,(p[0][11:],p[3]))
print('calls',n,'errors',c['ERR'])
for k,v in c.most_common(14):
    if k!='ERR': print(v,ex[k],k)
