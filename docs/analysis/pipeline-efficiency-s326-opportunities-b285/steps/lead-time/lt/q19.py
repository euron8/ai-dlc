import sys,os,re,json; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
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
RD={"grep","sed","cat","ls","awk","head","tail","wc","find","rg","nl","cut","sort","jq","stat","diff"}
for sp in (323,324):
    a=collections.defaultdict(lambda:[0,0.0,0.0,0])
    for m,c in calls.items():
        if c["s"]!=sp: continue
        f=fam(c)
        k=None
        if f[0]=="Bash" and f[1].startswith("sh:") and f[1][3:] in RD: k="bash-read"
        elif f[0].endswith("ctx_execute"): k="ctx_execute"
        if not k: continue
        for key in ((k,c["cls"]=="other"),(k,"ALL")):
            x=a[key]; x[0]+=1; x[1]+=t[m][0]; x[2]+=t[m][2]; x[3]+=c["uu"][3]
    for k,x in sorted(a.items(), key=str): print("s%d %-30s calls %5d active %.2fh model %.2fh out %.2fM"%(sp,k,x[0],x[1]/3600,x[2]/3600,x[3]/1e6))
# gate-validation.md reads and compactions within gate-validation
for sp in (323,324):
    n=0;err=0;by=0
    for m,c in calls.items():
        if c["s"]!=sp: continue
        for b in c["b"]:
            if b[0]=="tu" and b[1]=="Read" and "gate-validation.md" in b[3]:
                n+=1; r=res.get(b[2])
                if r and r["err"]: err+=1
                elif r: by+=r["b"]
    cg=sum(1 for c in comps if not c.get("cs") and c["s"]==sp and c["st"].split("[")[0]=="gate-validation")
    print("s%d gate-validation.md Reads %d denied %d bytes %.1fMB; compactions inside gate-validation %d"%(sp,n,err,by/1e6,cg))
