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
RX=re.compile(r"steps/[A-Za-z_-]+\.md|skills/ai-dlc/SKILL\.md|rule-bodies|\.claude/rules")
def classify(c):
    tus=[b for b in c["b"] if b[0]=="tu"]
    if not tus: return None
    b=tus[0]
    if b[1]=="Bash" and RX.search(b[3]): return "Bash/shell read of rule/step text"
    if b[1] and b[1].endswith("ctx_execute") and RX.search(b[3]): return "ctx_execute on rule/step text"
    if b[1]=="Read" and RX.search(b[3]): return "Read of rule/step text"
    return None
B=T("2026-11-22T17:44:05Z")
for label,sel in (("s323",lambda c:c["s"]==323),("s324 all",lambda c:c["s"]==324),("s324 <0.1229",lambda c:c["s"]==324 and c["t0"]<B),("s324 >=0.1229",lambda c:c["s"]==324 and c["t0"]>=B)):
    g=collections.Counter(); h=collections.Counter(); n=0
    for m,c in calls.items():
        if not sel(c): continue
        n+=1; k=classify(c)
        if k: g[k]+=1; h[k]+=t[m][0]
    print(label,"calls",n,{k:(v,round(h[k]/3600,2)) for k,v in g.items()}, "per 1000 calls:",{k:round(1000*v/n,1) for k,v in g.items()})
