import sys,os,re,json; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections, statistics as S, datetime as dt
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
def stats(label, sel):
    R=[]
    for c in comps:
        if c.get("cs") or not sel(c): continue
        o=order[c["u"]]; ci=c["ci"]
        if ci>=len(o): continue
        win=[calls[m] for m in o[ci:ci+40]]
        # recovery window: calls with recov flag
        rec=[(m,calls[m]) for m in o[ci:ci+40] if calls[m]["recov"]]
        first=t[o[ci]][0]
        rbytes=0; rden=0; nread=0
        for m,cc in rec:
            for b in cc["b"]:
                if b[0]=="tu":
                    r=res.get(b[2])
                    if b[1]=="Read": nread+=1
                    if r:
                        rbytes+=0 if r["err"] else r["b"]
                        if r["err"]: rden+=1
        adv=sum(1 for cc in win if any(b[0]=="tu" and b[1] and "advisor" in b[1] for b in cc["b"]))>0
        R.append((len(rec),sum(t[m][0] for m,_ in rec),first,rbytes,rden,nread,adv))
    if not R: print(label,"n=0"); return
    print("%-34s n %3d | recovery-flag calls/comp mean %.1f median %s | active h/comp %.3f (total %.2fh) | first-call s median %.1f | recovery result KB/comp %.0f | denied/comp %.2f | Reads/comp %.1f | advisor within 40 calls %d%%"%(label,len(R),S.mean(r[0] for r in R),S.median(r[0] for r in R),S.mean(r[1] for r in R)/3600,sum(r[1] for r in R)/3600,S.median(r[2] for r in R),S.mean(r[3] for r in R)/1000,S.mean(r[4] for r in R),S.mean(r[5] for r in R),100*sum(1 for r in R if r[6])//len(R)))
B=T("2026-11-21T20:27:45Z"); B2=T("2026-11-26T15:29:36Z"); B3=T("2026-11-29T03:38:39Z")
stats("s323 all",lambda c:c["s"]==323)
stats("s324 all",lambda c:c["s"]==324)
stats("s324 before 0.1205 (to 11-21 20:27Z)",lambda c:c["s"]==324 and c["f"]<B)
stats("s324 0.1205..0.1257",lambda c:c["s"]==324 and B<=c["f"]<B2)
stats("s324 after 0.1257 digest chunks",lambda c:c["s"]==324 and B2<=c["f"]<B3)
stats("s324 after 0.1278",lambda c:c["s"]==324 and c["f"]>=B3)
# compactions per step in s324 + per day
byday=collections.Counter()
for c in comps:
    if not c.get("cs") and c["s"]==324: byday[dt.datetime.fromtimestamp(c["f"],dt.UTC).strftime("%m-%d")]+=1
print(sorted(byday.items()))
# compaction trigger tokens by day
pt=collections.defaultdict(list)
for c in comps:
    if not c.get("cs") and c["s"]==324 and c.get("preTokens"): pt[dt.datetime.fromtimestamp(c["f"],dt.UTC).strftime("%m-%d %H")].append(c["preTokens"])
big=[(k,v) for k,v in pt.items() if max(v)>300000]
print("compactions with preTokens>300k:",sum(1 for c in comps if c["s"]==324 and not c.get('cs') and (c.get('preTokens') or 0)>300000),"of",sum(1 for c in comps if c["s"]==324 and not c.get('cs')))
