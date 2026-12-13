import sys,os,re,json; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections, datetime as dt
from fam import fam
calls, ivs, res, comps, flows, order = pickle.load(open("lib.pkl","rb"))
def T(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
t=collections.defaultdict(lambda:[0.0,0.0,0.0,0.0])
for u,s,st,d,cls,mid,sk,ty,det in ivs:
    if mid is None: continue
    x=t[mid]
    if d<=300:
        x[0]+=d
        if sk=="model": x[2]+=d
        elif sk.startswith("tool:"): x[3]+=d
    else: x[1]+=d
# top scripts in gate-validation, s323 vs s324
for sp in (323,324):
    sc=collections.Counter(); h=collections.Counter()
    for m,c in calls.items():
        if c["s"]!=sp or c["step"].split("[")[0]!="gate-validation": continue
        for b in c["b"]:
            if b[0]=="tu" and b[1]=="Bash":
                f=fam({"b":[b]})[1]
                if f.startswith("script:"): sc[f[7:]]+=1; h[f[7:]]+=t[m][0]/max(1,len([x for x in c["b"] if x[0]=="tu"]))
    print("== s%d gv scripts"%sp, sum(sc.values()))
    for k,v in sc.most_common(14): print("   %-40s %5d %.2fh"%(k,v,h[k]/3600))
# snapshot-update ops
for sp in (323,324):
    ops=collections.Counter(); n=0; typed=0; multi=0
    for m,c in calls.items():
        if c["s"]!=sp: continue
        for b in c["b"]:
            if b[0]=="tu" and b[1]=="Bash" and "snapshot-update.sh" in b[3]:
                n+=1
                fl=re.findall(r"--[a-z][a-z-]+",b[3])
                for x in set(fl): ops[x]+=1
                if len(b[3])>=880: typed+=1
                if len(set(fl))>=3: multi+=1
    print("== s%d snapshot-update calls %d (>=880 chars cmd, i.e. long typed text: %d; >=3 distinct flags: %d)"%(sp,n,typed,multi), ops.most_common(12))
# dispatch calls with out>=1000
for sp in (323,324):
    sel=[(m,c) for m,c in calls.items() if c["s"]==sp and [b for b in c["b"] if b[0]=="tu"] and [b for b in c["b"] if b[0]=="tu"][0][1] in("Agent","Task") and c["uu"][3]>=1000]
    print("== s%d first-tool Agent with >=1000 out tokens: n %d model %.2fh act %.2fh out %.2fM mean out %.0f"%(sp,len(sel),sum(t[m][2] for m,c in sel)/3600,sum(t[m][0] for m,c in sel)/3600,sum(c["uu"][3] for m,c in sel)/1e6,sum(c["uu"][3] for m,c in sel)/max(1,len(sel))))
    pl=[]
    for m,c in calls.items():
        if c["s"]!=sp: continue
        for b in c["b"]:
            if b[0]=="tu" and b[1] in ("Agent","Task"):
                mm=re.search(r"plen=(\d+)",b[3]); pl.append(int(mm.group(1)))
    small=sum(1 for x in pl if x<800)
    print("   Agent tool_use %d, prompt <800 chars (reference-style) %d (%.0f%%), >=2500 chars %d"%(len(pl),small,100*small/len(pl),sum(1 for x in pl if x>=2500)))
