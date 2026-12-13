import json,re,collections
R=[json.loads(l) for l in open("calls.jsonl")]
def fam(c):
    m=re.search(r"([\w.-]+\.sh)\b",c)
    if re.search(r"pytest",c): return "pytest"
    if m: return m.group(1)
    m=re.search(r"\b(aws|jq|sleep|until|while|python3?|curl|docker|cdk|npx|npm|git \w+|cat|grep|cd)\b",c)
    return m.group(1) if m else c.split()[0][:20] if c.split() else "?"
for S in (325,326):
    sel=[r for r in R if r["sprint"]==S and r["kind"]=="sub" and r["role"]=="ops"]
    print("== ops s",S,"calls",len(sel),"tool secs",round(sum(r["lat"] for r in sel)),"=",round(sum(r["lat"] for r in sel)/3600,2),"h")
    a=collections.defaultdict(lambda:[0,0.0]); mx=[]
    for r in sel:
        k=r["tool"]+":"+(fam(r["cmd"]) if r["tool"]=="Bash" else "")
        a[k][0]+=1;a[k][1]+=r["lat"]
    for k,v in sorted(a.items(),key=lambda kv:-kv[1][1])[:8]: print(f"   {k[:36]:36} {v[0]:4d} {v[1]:7.0f}s")
    for r in sorted(sel,key=lambda r:-r["lat"])[:5]: print("   longest",round(r["lat"]),r["tool"],r["cmd"][:110].replace("\n"," "))
