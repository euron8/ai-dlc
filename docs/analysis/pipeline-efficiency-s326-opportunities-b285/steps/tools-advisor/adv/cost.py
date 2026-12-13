import json,glob,os,collections,datetime as dt,re
def T(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
ED=[(T(l.split("\t")[1]),int(l.split("\t")[0])) for l in open("/private/tmp/claude-501/s/585330788598/scratchpad/out/edges.tsv") if l[0].isdigit()]
def sp(t):
    x=T(t)
    for e,n in ED:
        if x<e: return n
R=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/")
C=json.load(open("calls.json"))
cache={}
rows=[]
for c in C:
    f=glob.glob(R+c["sess"]+".jsonl")[0]
    if f not in cache: cache[f]=open(f).read().split("\n")
    r=json.loads(cache[f][c["ln"]-1]); m=r["message"]; u=m.get("usage") or {}
    ctx=(u.get("input_tokens") or 0)+(u.get("cache_read_input_tokens") or 0)+(u.get("cache_creation_input_tokens") or 0)
    rows.append(dict(sprint=sp(c["ts"]),sess=c["sess"],ts=c["ts"],model=m.get("model"),ctx=ctx,secs=c["secs"],err=c["err"],noresult=c["noresult"],outtok=len(c["text"] or "")/3.6,comp=c["comp_ts"] is not None))
json.dump(rows,open("cost.json","w"))
for S in (325,326):
    g=[r for r in rows if r["sprint"]==S and not r["err"] and not r["noresult"]]
    n=len(g); sec=sum(r["secs"] for r in g); ctx=sum(r["ctx"] for r in g); out=sum(r["outtok"] for r in g)
    lo=ctx/1e6*0.2+out/1e6*20; hi=ctx/1e6*4+out/1e6*20
    ss=sorted(r["secs"] for r in g)
    print(f"s{S}: ok calls {n} err {sum(1 for r in rows if r['sprint']==S and r['err'])} noresult {sum(1 for r in rows if r['sprint']==S and r['noresult'])}; secs {sec:.0f} = {sec/3600:.2f} h median {ss[n//2]:.0f}s p90 {ss[int(.9*n)]:.0f}s; ctx proxy {ctx/1e6:.1f} M tok; out proxy {out/1e3:.0f}k tok; USD {lo:.0f} (all cache-read in) .. {hi:.0f} (all uncached)")
    print("   lead model split:",collections.Counter(r["model"] for r in g))
    print("   calls per lead session:",sorted(collections.Counter(r["sess"][:8] for r in g).values(),reverse=True)[:8])
