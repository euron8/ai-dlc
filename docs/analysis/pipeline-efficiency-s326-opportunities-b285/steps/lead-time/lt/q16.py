import sys,os,re,json; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections, statistics as S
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
print("same-session A/B (switch inside one session):")
for pre in ("e56cbcad","c0afdac6"):
    g=collections.defaultdict(lambda:[0,0.0,0,[],0.0])
    for m,c in calls.items():
        if c["s"]!=324 or not c["u"].startswith(pre) or t[m][2]<=0: continue
        a=g[c["model"]]; a[0]+=1; a[1]+=t[m][2]; a[2]+=c["uu"][3]; a[3].append(t[m][2]); a[4]+=t[m][0]
    for k,a in g.items(): print("  %s %-12s n %4d model %.2fh out %.2fM s/1k %.2f median call %.1fs mean call %.1fs out/call %.0f"%(pre,k,a[0],a[1]/3600,a[2]/1e6,a[1]/a[2]*1000,S.median(a[3]),a[1]/a[0],a[2]/a[0]))
print("by step x model (s324): calls, model s/call, out/call, s/1k")
for st in ("gate-validation","implementation","stories-test-strategy","deploy-validate","retro"):
    for mdl in ("qwen38flash","deepseek41"):
        L=[(m,c) for m,c in calls.items() if c["s"]==324 and c["step"].split("[")[0]==st and c["model"]==mdl and t[m][2]>0]
        if len(L)<30: continue
        h=sum(t[m][2] for m,c in L); o=sum(c["uu"][3] for m,c in L)
        print("  %-24s %-12s n %4d model %.2fh  %.1f s/call  out/call %.0f  s/1k %.1f"%(st,mdl,len(L),h/3600,h/len(L),o/len(L),h/o*1000))
# what-if
dm=sum(t[m][2] for m,c in calls.items() if c["s"]==324 and c["model"]=="deepseek41"); do=sum(c["uu"][3] for m,c in calls.items() if c["s"]==324 and c["model"]=="deepseek41" and t[m][2]>0)
qm=sum(t[m][2] for m,c in calls.items() if c["s"]==324 and c["model"]=="qwen38flash"); qo=sum(c["uu"][3] for m,c in calls.items() if c["s"]==324 and c["model"]=="qwen38flash" and t[m][2]>0)
print("deepseek model h %.2f out %.2fM; at qwen s/1k (%.2f) would be %.2f h; saving %.2f h (UPPER BOUND, same output tokens)"%(dm/3600,do/1e6,qm/qo*1000,do*qm/qo/3600,(dm-do*qm/qo)/3600))
