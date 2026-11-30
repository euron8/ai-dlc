import sys,os,re,json; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections, datetime as dt, statistics as S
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
CUT=[("W1 0.1195-0.1198","2026-11-20T22:00:00Z"),("W2 0.1199-0.1226 (0.1199,0.1205 in)","2026-11-21T18:52:54Z"),
 ("W3 0.1230-0.1235 (0.1229 in)","2026-11-22T17:44:05Z"),("W4 0.1241-0.1256 (0.1241 in)","2026-11-25T14:03:05Z"),
 ("W5 0.1258-0.1265 (0.1257,0.1260 in)","2026-11-26T15:29:36Z"),("W6 0.1271-0.1273 (0.1270 in)","2026-11-27T04:23:22Z"),
 ("W7 0.1277 (0.1275 in)","2026-11-28T02:52:18Z"),("W8 0.1281 (0.1278 in)","2026-11-29T03:38:39Z"),("END","2026-11-29T22:00:00Z")]
TS=[T(c[1]) for c in CUT]
def win(f):
    for i in range(len(TS)-1):
        if TS[i]<=f<TS[i+1]: return i
    return None
W=collections.defaultdict(lambda:collections.Counter())
H=collections.defaultdict(lambda:collections.defaultdict(float))
sp={}
for l in open("/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/spawns.jsonl"):
    r=json.loads(l)
    if r["sprint"]!=324: continue
    i=win(T(r["start"]))
    if i is not None: W[i]["spawns"]+=1
for m,c in calls.items():
    if c["s"]!=324: continue
    i=win(c["t0"])
    if i is None: continue
    w=W[i]; w["calls"]+=1; H[i]["act"]+=t[m][0]; H[i]["model"]+=t[m][2]; H[i]["tool"]+=t[m][3]; H[i]["out"]+=c["uu"][3]
    tus=[b for b in c["b"] if b[0]=="tu"]
    if not tus: w["textonly"]+=1
    f=fam(c)
    if f[0]=="Yield": w["yield"]+=1
    if f[0]=="Bash" and f[1].startswith("script:snapshot-update"): w["snapshot-update"]+=1
    if any(b[1]=="Bash" and "snapshot-update.sh" in b[3] for b in tus): w["snap_any"]+=1
    if any(b[1] and "advisor" in b[1] for b in tus): w["advisor"]+=1
    if any(b[1] in("Agent","Task") for b in tus): w["agent_calls"]+=1
    if any(b[1] and b[1].endswith("ctx_execute") for b in tus): w["ctx_execute"]+=1
    if f[0]=="Bash" and (f[1].startswith("sh:") and f[1][3:] in("grep","sed","cat","ls","awk","head","tail","wc","find")): w["bashread"]+=1
    if sb:=c["step"].split("[")[0]=="gate-validation": w["gv_calls"]+=1
    for b in tus:
        if b[1]!="Read": continue
        w["reads"]+=1
        p=b[3]; ch=("|o" in p) and not re.search(r"\|oNone lNone",p)
        if ch: w["reads_chunked"]+=1
        r=res.get(b[2])
        if r is not None:
            if r["err"]:
                w["reads_err"]+=1
                if "over the on" in r["head"]: w["reads_overlimit"]+=1
                elif "post-compact" in r["head"]: w["reads_recov_deny"]+=1
        if "/steps/" in p: w["stepreads"]+=1
for c in comps:
    if c["s"]==324 and not c.get("cs"):
        i=win(c["f"])
        if i is not None: W[i]["comp"]+=1
for i in range(len(TS)-1):
    w=W[i]; h=H[i]; n=w["calls"]; sps=max(w["spawns"],1)
    print("%-38s spawns %3d calls %5d (per spawn %.1f) act %.1fh model %.1fh tool %.1fh out %.2fM comp %2d | textonly %d yield %d advisor %d agentcalls %d snapshot %d ctxexec %d bashread %d gv %d | Reads %d chunked %d err %d overlimit %d recovdeny %d stepreads %d"%(
        CUT[i][0],w["spawns"],n,n/sps,h["act"]/3600,h["model"]/3600,h["tool"]/3600,h["out"]/1e6,w["comp"],w["textonly"],w["yield"],w["advisor"],w["agent_calls"],w["snap_any"],w["ctx_execute"],w["bashread"],w["gv_calls"],w["reads"],w["reads_chunked"],w["reads_err"],w["reads_overlimit"],w["reads_recov_deny"],w["stepreads"]))
