import json,glob,os,random,re
R=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/")
rows=json.load(open("srv.json"))
random.seed(285)
sub=[r for r in rows if r["kind"]=="sub" and r["ain"] is not None]
S=random.sample(sub,40)
paths={os.path.basename(p)[:-6]:p for p in glob.glob(R+"*/subagents/*.jsonl")}
out=[]
for k,r in enumerate(sorted(S,key=lambda r:r["ts"])):
    L=[json.loads(l) for l in open(paths[r["unit"]],errors="replace") if '"timestamp"' in l]
    i=next(i for i,x in enumerate(L) if x["timestamp"]==r["ts"])
    # find result position
    j=i
    for jj in range(i,min(i+8,len(L))):
        if "advisor_tool_result" in json.dumps(L[jj].get("message",{}).get("content"))[:3000]: j=jj; break
    pre=""; post=[]
    for x in reversed(L[max(0,i-6):i+1]):
        c=x.get("message",{}).get("content")
        if x["type"]=="assistant" and isinstance(c,list):
            t=" ".join(b.get("text","") for b in c if isinstance(b,dict) and b.get("type")=="text")
            if t.strip(): pre=t.strip()[:260]; break
    n=0
    for x in L[j+1:j+14]:
        c=x.get("message",{}).get("content")
        if x["type"]=="assistant" and isinstance(c,list):
            for b in c:
                if b.get("type")=="text" and b["text"].strip(): post.append("SAY "+re.sub(r"\s+"," ",b["text"])[:330]); n+=1
                elif b.get("type")=="thinking" and b.get("thinking"): post.append("THK "+re.sub(r"\s+"," ",b["thinking"])[:330]); n+=1
                elif b.get("type")=="tool_use": post.append("USE "+b["name"]+" "+re.sub(r"\s+"," ",json.dumps(b["input"]))[:90]); n+=1
        if n>=4: break
    out.append(f"## S{k:02d} s{r['sprint']} {r['role']} {r['ts'][5:19]} adv_out_tok={r['aout']}\n PRE: {re.sub(chr(10),' ',pre)}\n "+"\n ".join(post))
open("samp.txt","w").write("\n".join(out)); print(len("\n".join(out)))
