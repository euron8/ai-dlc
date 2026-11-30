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
    agg=collections.defaultdict(lambda:[0,0.0,0.0,0,0])
    for (u,s,ci,kind,name,summ,sz) in flows:
        if s!=sp or kind!="utext": continue
        if name.startswith("Stop hook feedback"): k="stop:"+name[20:24]
        elif name.startswith("<task-notification>"): k="task-notification"
        elif name.startswith("Another Claude"): k="peer-session-msg"
        else: continue
        o=order[u]
        if ci>=len(o): continue
        m=o[ci]; c=calls[m]
        a=agg[k]; a[0]+=1; a[1]+=t[m][0]; a[2]+=t[m][2]; a[3]+=c["uu"][3]; a[4]+= 0 if any(b[0]=="tu" for b in c["b"]) else 1
    print("== s%d first call after each wake-type user text"%sp)
    for k,a in sorted(agg.items()): print("   %-20s n %4d next-call active %.2fh (%.1fs avg) model %.2fh out %.0fk tok text-only-next %d"%(k,a[0],a[1]/3600,a[1]/a[0],a[2]/3600,a[3]/1000,a[4]))
