import sys,os,re,json; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections, datetime as dt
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
CUT=[("pre-0.1199","2026-11-20T00:00:00Z"),("0.1199-0.1229","2026-11-21T18:52:54Z"),("0.1230-0.1269","2026-11-22T17:44:05Z"),("0.1271-0.1274 (0.1270 in)","2026-11-27T04:23:22Z"),("0.1277+ (0.1275)","2026-11-28T02:52:18Z"),("END","2026-11-29T22:00:00Z")]
TS=[T(c[1]) for c in CUT]
def win(f):
    for i in range(len(TS)-1):
        if TS[i]<=f<TS[i+1]: return i
W=collections.defaultdict(collections.Counter); H=collections.defaultdict(float)
for m,c in calls.items():
    if c["s"]!=324: continue
    i=win(c["t0"]);
    if i is None: continue
    if c["step"].split("[")[0]!="gate-validation": continue
    W[i]["gv"]+=1; H[i]+=t[m][0]
    for b in c["b"]:
        if b[0]!="tu" or b[1]!="Bash": continue
        s=b[3]
        if re.search(r"gate-run\.sh\s+(close|arms)|gate-run\.sh",s): W[i]["gate-run"]+=1
        if re.search(r"gate-run\.sh\s+close",s): W[i]["gate-run close"]+=1
        if re.search(r"gate-transition\.sh",s): W[i]["gate-transition"]+=1
        if re.search(r"gate-checkpoint\.sh",s): W[i]["gate-checkpoint"]+=1
        if re.search(r"gate-checkpoint\.sh.*\brecord\b",s): W[i]["checkpoint record"]+=1
        if "wait-for-deliverable.sh" in s: W[i]["wfd"]+=1
        if "snapshot-update.sh" in s: W[i]["snap"]+=1
for i in range(len(TS)-1):
    w=W[i]; print("%-26s gv calls %5d active %.1fh | gate-run %3d close %3d | gate-transition %3d | gate-checkpoint %3d (record %3d) | wait-for-deliverable %3d | snapshot-update %3d"%(CUT[i][0],w["gv"],H[i]/3600,w["gate-run"],w["gate-run close"],w["gate-transition"],w["gate-checkpoint"],w["checkpoint record"],w["wfd"],w["snap"]))
