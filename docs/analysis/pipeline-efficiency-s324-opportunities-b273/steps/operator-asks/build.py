import json, re, sys, datetime as dt, collections
sys.path.insert(0,"/Users/n8/git/ai-dlc-wt-273-efficiency/docs/analysis/pipeline-efficiency-s323-opportunities-b261/scripts/asks")
from ans import kind
S="/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad"
def ts(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00"))
# engine timeline
TL=[]
for l in open(S+"/engine-timeline.txt"):
    if l.startswith("#") or not l.strip(): continue
    m=re.match(r"(\S+) (\S+) (\S+) ::",l)
    if m: TL.append((dt.datetime.fromisoformat(m.group(1)).astimezone(dt.timezone.utc),m.group(3)))
PRE=[("2026-11-20T15:48:00Z","0.1177.0 (self-update 0.1174->0.1177 at 15:48Z)"),("2026-11-20T19:43:00Z","0.1177.0 (reconcile to 0.1189.0 merged 19:43Z)")]
def engine(t):
    x=ts(t)
    if x<TL[0][0]:
        if x<ts("2026-11-20T15:48:00Z"): return "0.1174.0"
        if x<ts("2026-11-20T19:44:00Z"): return "0.1177.0->0.1189.0 pull in flight"
        if x<ts("2026-11-20T20:15:00Z"): return "0.1189.0"
        return "0.1190.0->0.1195.0 pulls"
    e=None
    for tt,v in TL:
        if tt<=x: e=v
    return e
CL={1:"C",2:"B",3:"C",4:"B",5:"B",6:"C",7:"B",8:"B",9:"D",10:"A",11:"B",12:"B",13:"B",14:"B",15:"B",16:"D",17:"D",18:"C",19:"C",20:"D",21:"B",22:"C",23:"C",24:"C",25:"C",26:"C",27:"C",28:"C",29:"C",30:"D",31:"C",32:"C",33:"C",34:"B",35:"D",36:"D",37:"C",38:"C",39:"C",40:"C",41:"C",42:"B",43:"B",44:"C",45:"D",46:"A",47:"E",48:"E",49:"B",50:"D",51:"A",52:"B",53:"B",54:"B",55:"B",56:"B",57:"C",58:"A",59:"D",60:"D",61:"C",62:"E",63:"A",64:"B",65:"A",66:"B",67:"A",68:"D",69:"D"}
def load(sp):
    out=[]
    for l in open("asks.jsonl"):
        o=json.loads(l)
        if o["kind"]=="ask" and o["sprint"]==sp: out.append(o)
    return out
a24=load(324); a23=[o for o in load(323) if o["start"]>="2026-11-13T08:00:00Z"]
rows=[]
def short(q): return re.sub(r"\s+"," ",(q.get("question") or ""))[:95]
cnt=collections.defaultdict(lambda:[0,0.0])
for i,o in enumerate(a24,1):
    ks=[kind(q,o["ans"])[0] for q in o["qs"]]
    cl=CL[i]; cnt[cl][0]+=1; cnt[cl][1]+=o["wait"]/60
    rows.append((i,o["start"][:16],o["sess"][:6],o["step"],engine(o["start"]),round(o["wait"]/60,1),o["qs"][0].get("header"),"/".join(sorted(set(ks))),cl))
json.dump(rows,open("table324.json","w"))
print("class totals s324:",{k:(v[0],round(v[1])) for k,v in sorted(cnt.items())}, "n",sum(v[0] for v in cnt.values()),"min",round(sum(v[1] for v in cnt.values())))
# pre/post install of 0.1194.0 delivering pull (2026-11-21T00:58:34Z)
INS="2026-11-21T00:58:34Z"
pre=[o for o in a24 if o["start"]<INS]; post=[o for o in a24 if o["start"]>=INS]
print("pre-install asks",len(pre),round(sum(o['wait'] for o in pre)/60,1),"min; post",len(post),round(sum(o['wait'] for o in post)/60,1))
# mechanical rec stats both sprints
def mech(a):
    c=collections.Counter(); m=collections.Counter()
    for o in a:
        ks=[kind(q,o["ans"])[0] for q in o["qs"]]
        anyrec=any(any("recommend" in (x.get("label") or "").lower() for x in q.get("options",[])) for q in o["qs"])
        if all(k=="REC" for k in ks): t="all-REC-taken"
        elif any(k=="REC" for k in ks): t="some-REC-taken"
        elif anyrec: t="rec-marked-not-taken"
        else: t="no-rec-marked"
        c[t]+=1; m[t]+=o["wait"]/60
    return {k:(c[k],round(m[k])) for k in c}
print("mech s324",mech(a24)); print("mech s323",mech(a23))
print("s323 asks",len(a23),round(sum(o['wait'] for o in a23)/60))
# lane naming: question text mentions lane/hold
rx=re.compile(r"\blanes?\b|holds?\b|held\b",re.I)
def lane(a):
    n=0;nm=[]
    for o in a:
        t=" ".join((q.get("question") or "")+" "+" ".join((x.get("description") or "")+x.get("label","") for x in q.get("options",[])) for q in o["qs"])
        if re.search(r"\blanes?\b",t,re.I): n+=1; nm.append(o["start"][5:16])
    return n,nm
print("asks whose text says lane s324",lane(a24),"s323",lane(a23)[0])
