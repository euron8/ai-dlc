import sys,os,re; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections, statistics as S
from fam import fam, bash_fam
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
SP=(323,324)
def tus(c): return [b for b in c["b"] if b[0]=="tu"]
def tname(b): return b[1]
bymid=collections.defaultdict(list)
for tid,r in res.items():
    if r["mid"]: bymid[r["mid"]].append(r)
def stat(name, pred, out):
    for sp in SP:
        n=0;a=0.0;mh=0.0;th=0.0;o=0
        for m,c in calls.items():
            if c["s"]!=sp or not (pred(m,c) if (pred.__code__.co_argcount-len(pred.__defaults__ or ()))==2 else pred(c)): continue
            n+=1;a+=t[m][0];mh+=t[m][2];th+=t[m][3];o+=c["uu"][3]
        out.append("%-44s s%d calls %5d active %.2fh model %.2fh tool %.2fh out %.2fMtok"%(name,sp,n,a/3600,mh/3600,th/3600,o/1e6))
out=[]
# classes
for cl in sorted(set(c["cls"] for c in calls.values())):
    stat("cls="+cl, lambda m,c,cl=cl:c["cls"]==cl, out)
out.append("")
# 7.1a recovery flag (calls from compaction until first non-Read/Grep/Glob tool)
stat("7.1a recov flag", lambda m,c:c["recov"], out)
def isadv(c): return any(b[1] and "advisor" in b[1] for b in tus(c))
stat("   advisor consult calls", isadv, out)
# 7.1b dispatch
def isagent(c):
    tt=tus(c); return bool(tt) and tt[0][1] in ("Agent","Task")
stat("7.1b first tool Agent/Task", isagent, out)
def plen(c):
    for b in tus(c):
        if b[1] in ("Agent","Task"):
            mm=re.search(r"plen=(\d+)",b[3]); return int(mm.group(1)) if mm else 0
    return 0
for sp in SP:
    pl=[plen(c) for c in calls.values() if c["s"]==sp and isagent(c)]
    print("dispatch s%d n%d prompt chars median %d mean %d sum %.2fM"%(sp,len(pl),S.median(pl),sum(pl)/len(pl),sum(pl)/1e6))
# refused dispatch
for sp in SP:
    nref=0;nd=0;ndel=0
    for m,c in calls.items():
        if c["s"]!=sp: continue
        for b in tus(c):
            if b[1] in ("Agent","Task"):
                r=res.get(b[2])
                nd+=1
                if r and r["err"]:
                    nref+=1
                    if "Deliverable" in r["head"]: ndel+=1
    print("dispatch tool_use s%d total %d errored/denied %d (head mentions Deliverable %d)"%(sp,nd,nref,ndel))
# 7.1c step-file reads
def readpath(b): return b[3].split(" |")[0] if b[1]=="Read" else ""
for sp in SP:
    cnt=collections.Counter(); den=collections.Counter(); byt=collections.Counter()
    for m,c in calls.items():
        if c["s"]!=sp: continue
        for b in tus(c):
            if b[1]=="Read" and "/steps/" in b[3]:
                f=os.path.basename(readpath(b)); cnt[f]+=1
                r=res.get(b[2])
                if r is None: continue
                if r["err"]: den[f]+=1
                else: byt[f]+=r["b"]
    print("step-file Reads s%d total %d denied/err %d bytes %.1fMB; top:"%(sp,sum(cnt.values()),sum(den.values()),sum(byt.values())/1e6), cnt.most_common(6), "denied", den.most_common(4))
# 7.1d snapshot
def is_snap(c):
    return any(b[1]=="Bash" and "snapshot-update.sh" in b[3] for b in tus(c))
stat("7.1d snapshot-update.sh calls", is_snap, out)
for sp in SP:
    prev=None;b2b=0;bh=0.0; typed=0;th=0.0
    for u,mids in order.items():
        for m in mids:
            c=calls[m]
            if c["s"]!=sp: prev=None; continue
            sn=is_snap(c)
            if sn and prev: b2b+=1; bh+=t[m][0]
            if sn and any(b[1]=="Bash" and "snapshot-update.sh" in b[3] and len(b[3])>0 for b in tus(c)): pass
            prev=sn
    print("snapshot back-to-back s%d: %d calls %.2fh"%(sp,b2b,bh/3600))
# 7.1f shell reads
RD=re.compile(r"^(grep|sed|cat|ls|awk|head|tail|rg|wc|find|nl|cut|sort|jq|stat|file|diff)$")
def is_shellread(c):
    tt=tus(c)
    if not tt: return False
    b=tt[0]
    if b[1]=="Bash":
        f=bash_fam(b[3]); return f.startswith("sh:") and RD.match(f[3:]) is not None
    if b[1] and b[1].endswith("ctx_execute"): return True
    return False
stat("7.1f shell reads (Bash read-cmds + ctx_execute)", is_shellread, out)
stat("   Bash read cmds only", lambda m,c: bool(tus(c)) and tus(c)[0][1]=="Bash" and bash_fam(tus(c)[0][3])[3:] in ("grep","sed","cat","ls","awk","head","tail","rg","wc","find") and bash_fam(tus(c)[0][3]).startswith("sh:"), out)
stat("   ctx_execute only", lambda m,c: bool(tus(c)) and (tus(c)[0][1] or "").endswith("ctx_execute"), out)
# text only
stat("text-only turn (no tool)", lambda m,c: not tus(c), out)
# 7.1g stop-hook injections
for sp in SP:
    n=0
    for f in flows:
        if f[1]==sp and f[3]=="utext" and f[4].startswith("Stop hook feedback"): n+=1
    print("Stop hook feedback user records s%d: %d"%(sp,n))
print("\n".join(out))
