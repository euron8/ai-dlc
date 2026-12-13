import json,os,re,datetime as dt,collections
ROOT=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
def ts(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
OP=[json.loads(l) for l in open("ex/oplog.jsonl")]
sel=[o for o in OP if o["sprint"] in (325,326) and o["cls"] in("human","pause")]
def txt(c):
    if isinstance(c,str): return c
    if isinstance(c,list): return " ".join(x.get("text","") for x in c if isinstance(x,dict) and x.get("type")=="text")
    return ""
cache={}
def load(unit):
    if unit in cache: return cache[unit]
    recs=[]
    for l in open(ROOT+"/"+unit+".jsonl",errors="replace"):
        try:r=json.loads(l)
        except: continue
        if r.get("timestamp"): recs.append((ts(r["timestamp"]),r))
    cache[unit]=recs; return recs
rows=[]
for o in sel:
    recs=load(o["unit"]); h=""; la=""
    for tt,r in recs:
        if tt<=o["t0"]+0.01 and r.get("type")=="assistant":
            x=txt((r.get("message") or {}).get("content"))
            if x.strip(): la=x
        if abs(tt-o["t1"])<0.01 and not h:
            h=txt((r.get("message") or {}).get("content")) if r.get("type")=="user" else json.dumps(r.get("attachment") or {})[:200]
    rows.append((o,h,la))
def cat(o,h,la):
    hl=h.lower()
    if re.search(r"merge|approved|merge it",hl) and len(h)<60: return "merge-approval(update pull)"
    if "ai-dlc-update" in hl or "/ai-dlc" in hl and "resume" in hl: return "slash-resume/update start"
    if o["cls"]=="pause": return "pause-flag"
    if re.search(r"resume|continue|go|eta|status",hl) and len(h)<40: return "nudge/resume"
    return "other-human"
C=collections.defaultdict(lambda:[0,0.0])
for o,h,la in rows:
    k=(o["sprint"],cat(o,h,la)); C[k][0]+=1; C[k][1]+=o["gap"]
for k in sorted(C): print(k,C[k][0],round(C[k][1]/3600,2))
json.dump([(o,h[:200],la[-300:]) for o,h,la in rows],open("pwrows.json","w"))
print("update-session units (pre-step, ai-dlc-update) share:")
