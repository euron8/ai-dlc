import glob,os,re,json,datetime as dt,pickle
ROOT=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
def ts(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
W0=ts("2026-11-29T20:00:00Z"); W1=ts("2026-12-12T20:00:00Z")
pat=re.compile(r'"timestamp":"([^"]+)"')
U={}
files=glob.glob(ROOT+"/*.jsonl")+glob.glob(ROOT+"/*/subagents/*.jsonl")
n=0
for p in files:
    if os.path.getmtime(p)<W0: continue
    n+=1
    kind="sub" if "/subagents/" in p else "lead"
    sess=os.path.basename(os.path.dirname(os.path.dirname(p))) if kind=="sub" else os.path.basename(p)[:-6]
    L=[]
    for l in open(p,errors="replace"):
        if '"type":"assistant"' not in l and '"type":"user"' not in l: continue
        m=pat.search(l)
        if not m: continue
        t=m.group(1)
        if t<"2026-11-29T20:00" or t>"2026-12-12T20:01": continue
        L.append(ts(t))
    if L: U[p]=(kind,sess,os.path.basename(p)[:-6],sorted(L))
pickle.dump(U,open("lanes.pkl","wb"))
print(n,len(U))
