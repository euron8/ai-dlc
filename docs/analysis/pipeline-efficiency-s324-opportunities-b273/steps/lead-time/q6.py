import sys,os,re,json; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections, datetime as dt, statistics as S
calls, ivs, res, comps, flows, order = pickle.load(open("lib.pkl","rb"))
def T(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
SPLIT=T("2026-11-29T03:38:39Z")   # 0.1278.0 installed with 0.1281.0
SPL2=T("2026-11-22T17:44:05Z")    # 0.1229.0 installed
def grp(t0):
    return "s323" if False else None
def run(label, sel):
    tot=collections.Counter(); files=collections.defaultdict(list)
    for m,c in calls.items():
        if not sel(c): continue
        tot["calls"]+=1
        for b in c["b"]:
            if b[0]!="tu" or b[1]!="Read": continue
            p=b[3]; path=p.split(" |")[0]; ch=bool(re.search(r"\|o(?!None)\S* l(?!None)",p)) or ("|o" in p and "lNone" not in p)
            r=res.get(b[2])
            if r is None: continue
            tot["reads"]+=1; tot["bytes"]+=0 if r["err"] else r["b"]; tot["chunked"]+=ch
            if r["err"]:
                tot["err"]+=1
                if "over the on" in r["head"]: tot["overlimit"]+=1
            files[(c["u"],path)].append((c["t0"],r["b"],r["err"],ch))
    nf=len(files); nr=tot["reads"]
    big=[(k,v) for k,v in files.items() if any(x[1]>16384 for x in v)]
    print("%-34s calls %5d Reads %4d (%.3f/call) chunked %.0f%% err %d (overlimit %d) bytes %.1fMB (%.1f KB/Read) distinct (unit,file) %d reads/file %.2f"%(label,tot["calls"],nr,nr/max(tot["calls"],1),100*tot["chunked"]/max(nr,1),tot["err"],tot["overlimit"],tot["bytes"]/1e6,tot["bytes"]/1e3/max(nr,1),nf,nr/max(nf,1)))
    return files
run("s323 all", lambda c:c["s"]==323)
run("s324 before 0.1278 (W1-W7)", lambda c:c["s"]==324 and c["t0"]<SPLIT)
run("s324 after 0.1278 (W8)", lambda c:c["s"]==324 and c["t0"]>=SPLIT)
run("s324 before 0.1229 (up to 11-22 17:44)", lambda c:c["s"]==324 and c["t0"]<SPL2)
run("s324 after 0.1229, before 0.1278", lambda c:c["s"]==324 and SPL2<=c["t0"]<SPLIT)
# step-file only
def stepsel(sp,lo,hi):
    return lambda c: c["s"]==sp and lo<=c["t0"]<hi
# Reads of files >16KB per window: how many Reads/file (chunks)
for label,sel in (("s323",lambda c:c["s"]==323),("s324 <0.1278",lambda c:c["s"]==324 and c["t0"]<SPLIT),("s324 >=0.1278",lambda c:c["s"]==324 and c["t0"]>=SPLIT)):
    rd=collections.defaultdict(list)
    for m,c in calls.items():
        if not sel(c): continue
        for b in c["b"]:
            if b[0]=="tu" and b[1]=="Read":
                r=res.get(b[2])
                if r is None or r["err"]: continue
                rd[b[3].split(" |")[0]].append(r["b"])
    # a "big file" = max single result >= 12KB (proxy for >16KB file read in chunks)
    nb=sum(1 for p,v in rd.items() if max(v)>=12000)
    print(label,"files read",len(rd),"files with a >=12KB result",nb, "reads per file (all files)", round(sum(len(v) for v in rd.values())/len(rd),2))
