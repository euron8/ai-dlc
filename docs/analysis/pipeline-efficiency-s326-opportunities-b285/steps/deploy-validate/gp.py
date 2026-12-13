import sys,datetime
def P(ts): return datetime.datetime.strptime(ts[:19],"%Y-%m-%dT%H:%M:%S")
f,t0,t1,th=sys.argv[1],sys.argv[2],sys.argv[3],float(sys.argv[4])*60
prev=None;pl=None
for l in open(f):
    if l[:4]!='2026':continue
    ts=l[:19]
    if not(t0<=ts<=t1):continue
    if prev:
        g=(P(ts)-P(prev)).total_seconds()
        if g>=th: print(prev[5:],'->',ts[5:],round(g/60,1),'min | before:',pl[22:110].replace('\n',' '),'| after:',l[20:100].rstrip())
    prev=ts;pl=l
