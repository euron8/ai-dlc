import sys,os; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections, datetime as dt
calls, ivs, res, comps, flows, order = pickle.load(open("lib.pkl","rb"))
def iso(f): return dt.datetime.utcfromtimestamp(f).strftime("%m-%d %H:%M")
# per unit, sequence of model runs in s324
byu=collections.defaultdict(list)
for m,c in calls.items():
    if c["s"]==324: byu[c["u"]].append((c["t0"],c["model"],c["step"],m))
for u,l in sorted(byu.items(), key=lambda kv:min(x[0] for x in kv[1])):
    l.sort()
    runs=[]
    for t0,mod,st,m in l:
        if runs and runs[-1][0]==mod: runs[-1][2]=t0; runs[-1][3]+=1
        else: runs.append([mod,t0,t0,1,st.split("[")[0]])
    print(u[:12], len(l), " | ".join("%s %s-%s n%d (%s)"%(r[0][:6],iso(r[1]),iso(r[2]),r[3],r[4][:12]) for r in runs))
# per step x model, s323 s324
for sp in (323,324):
    g=collections.defaultdict(collections.Counter)
    for c in calls.values():
        if c["s"]==sp: g[c["step"].split("[")[0]][c["model"]]+=1
    print(sp,{k:dict(v) for k,v in g.items()})
