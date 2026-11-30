import sys,os,re; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections
from fam import fam
calls, ivs, res, comps, flows, order = pickle.load(open("lib.pkl","rb"))
t=collections.defaultdict(lambda:[0.0,0.0,0.0,0.0])
for u,s,st,d,cls,mid,sk,ty,det in ivs:
    if mid is None: continue
    x=t[mid]
    if d<=300:
        x[0]+=d
        if sk=="model": x[2]+=d
        elif sk.startswith("tool:"): x[3]+=d
    else: x[1]+=d
def sb(st): return st.split("[")[0]
def famk(c):
    f=fam(c)
    if f[0]=="Bash":
        g=f[1]
        return "Bash "+("script" if g.startswith("script:") else g)
    if f[0].endswith("advisor") or "advisor" in f[0]: return "advisor"
    if f[0].endswith("ctx_execute"): return "ctx_execute"
    if f[0]=="Read": return "Read "+f[1]
    if f[0] in("Edit","Write","MultiEdit"): return f[0]+" "+f[1]
    return f[0]
def table(filt,title,top=26):
    A={}
    for sp in (323,324):
        d=collections.defaultdict(lambda:[0,0.0,0.0])
        for m,c in calls.items():
            if c["s"]!=sp or not filt(c): continue
            k=famk(c); a=d[k]; a[0]+=1; a[1]+=t[m][0]; a[2]+=c["uu"][3]
        A[sp]=d
    keys=set(A[323])|set(A[324])
    rows=sorted(keys,key=lambda k:-(A[324][k][0]-A[323][k][0]) if True else 0)
    n3=sum(v[0] for v in A[323].values()); n4=sum(v[0] for v in A[324].values())
    print("==",title,"s323 calls",n3,"s324 calls",n4,"delta",n4-n3)
    for k in rows[:top]:
        a=A[323][k]; b=A[324][k]
        print("  %-38s s323 %5d %.2fh | s324 %5d %.2fh | d calls %+5d d act %+.2fh"%(k[:38],a[0],a[1]/3600,b[0],b[1]/3600,b[0]-a[0],(b[1]-a[1])/3600))
    print("  ...bottom:")
    for k in rows[-6:]:
        a=A[323][k]; b=A[324][k]
        print("  %-38s s323 %5d | s324 %5d | d %+5d"%(k[:38],a[0],b[0],b[0]-a[0]))
table(lambda c:True,"ALL calls by family")
table(lambda c:c["cls"]=="other","cls=other by family")
table(lambda c:sb(c["step"])=="gate-validation","gate-validation step by family",18)
table(lambda c:sb(c["step"])=="stories-test-strategy","stories-test-strategy by family",12)
table(lambda c:sb(c["step"])=="implementation","implementation by family",12)
