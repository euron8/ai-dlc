import sys,os,re,json; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections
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
for sp in (323,324):
    for flag in ("--move-to-history","--row-delete","--row-add","--activity"):
        n=0;a=0;o=0;chars=0
        for m,c in calls.items():
            if c["s"]!=sp: continue
            if any(b[0]=="tu" and b[1]=="Bash" and "snapshot-update.sh" in b[3] and flag in b[3] for b in c["b"]):
                n+=1;a+=t[m][0];o+=c["uu"][3]
        print("s%d snapshot-update %-20s calls %4d active %.2fh out %.0fk tok"%(sp,flag,n,a/3600,o/1000))
    # budget refusals
    nref=0; nm=0
    for tid,r in res.items():
        pass
    for m,c in calls.items():
        if c["s"]!=sp: continue
        for b in c["b"]:
            if b[0]=="tu" and b[1]=="Bash" and "snapshot-update.sh" in b[3]:
                r=res.get(b[2])
                if r and r["err"]:
                    nref+=1
                    if "budget" in r["head"] or "move superseded" in r["head"]: nm+=1
    print("s%d snapshot-update errored %d of which budget/move-superseded %d"%(sp,nref,nm))
# compactions per unit gate-validation
