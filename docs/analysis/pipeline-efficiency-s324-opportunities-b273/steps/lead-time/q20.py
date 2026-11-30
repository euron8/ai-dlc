import sys,os,re,json; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections
from fam import fam
calls, ivs, res, comps, flows, order = pickle.load(open("lib.pkl","rb"))
for sp in (323,324):
    G=collections.defaultdict(lambda:[0,0,0,0])  # n, out tokens, thinking chars, text chars
    for m,c in calls.items():
        if c["s"]!=sp: continue
        f=fam(c); k=f[0]+" "+(f[1] if f[0]=="Bash" and not f[1].startswith("sh:") else "")
        if f[0]=="Bash": k="Bash script/git" if (f[1].startswith("script:") or f[1].startswith("git") or f[1].startswith("gh")) else "Bash shell read/other"
        elif f[0].endswith("ctx_execute"): k="ctx_execute"
        elif f[0] in ("Agent","Task"): k="Agent"
        elif f[0]=="no-tool": k="text-only"
        elif "advisor" in f[0]: k="advisor"
        elif f[0] in("Read","Grep","Glob"): k="Read/Grep/Glob"
        elif f[0] in("Edit","Write","MultiEdit"): k="Edit/Write"
        else: k="other tool"
        th=sum(b[1] for b in c["b"] if b[0]=="th"); tx=sum(b[1] for b in c["b"] if b[0]=="tx")
        for kk in (k,"ALL"):
            g=G[kk]; g[0]+=1; g[1]+=c["uu"][3]; g[2]+=th; g[3]+=tx
    print("== s%d"%sp)
    tot=G["ALL"][1]
    for k,g in sorted(G.items(), key=lambda kv:-kv[1][1]):
        print("  %-24s calls %5d out %.2fM (%.0f%%) | thinking chars %.1fM (~%.2fM tok at 3.5 c/t, %.0f%% of out) | text chars %.1fM (~%.2fM tok)"%(k,g[0],g[1]/1e6,100*g[1]/tot,g[2]/1e6,g[2]/3.5/1e6,100*g[2]/3.5/max(g[1],1),g[3]/1e6,g[3]/3.5/1e6))
