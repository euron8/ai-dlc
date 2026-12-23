import pickle,re,collections
C,ids,inp,out,T=pickle.load(open("s327.pkl","rb"))
CL,span,ref,bym=pickle.load(open("cls.pkl","rb"))
def fold(m):
    k=CL[m]
    if k.startswith("t "): 
        c=k[-2]
        k=next((v for v in set(CL.values()) if v.startswith(c+" ") ), "t")
    return k
g=collections.defaultdict(lambda:[0,0.0])
for m in C:
    a=g[fold(m)]; a[0]+=1; a[1]+=sum(T.get(m,[0,0,0]))/3600
print({k:(v[0],round(v[1],2)) for k,v in sorted(g.items(),key=lambda kv:-kv[1][1])})
sub=collections.defaultdict(lambda:[set(),0])
for m in C:
    if CL[m]!="b reading deliverables/subject" or not bym[m]: continue
    i=bym[m][0]; n,a=inp[i][0],inp[i][1]; c=a.get("command","") or a.get("code","")
    if n=="Read": k="Read tool"
    elif n!="Bash": k="ctx tools/other"
    elif re.search(r"rm -f",c): k="rm"
    else:
        v=re.sub(r"^\s*(cd [^;&\n]+(&&|;|\n)\s*)?(\w+=\S+[;\n]\s*)*","",c); w=v.split()[0] if v.split() else "?"
        k="bash "+(w if w in ("ls","grep","sed","cat","head","tail","wc","git","python3","for","awk","find","echo","jq","mkdir","cp","mv","test","[") else "other")
    sub[k][0].add(m)
for k,v in sorted(sub.items(),key=lambda kv:-len(kv[1][0]))[:14]: print(k,len(v[0]),"h %.2f"%(sum(sum(T.get(m,[0,0,0])) for m in v[0])/3600))
# tool hours by head
g=collections.Counter()
for m in C:
    if not bym[m]: continue
    i=bym[m][0]; c=inp[i][1].get("command","")
    k="git commit" if "git commit" in c else "git push" if "git push" in c else "advisor" if "advisor" in inp[i][0] else CL[m][0]
    g[k]+=T.get(m,[0,0,0])[1]/3600
print({k:round(v,2) for k,v in g.most_common(9)})
# recovery hook denial messages
h=collections.Counter()
for i in inp:
    t=out[i][0]
    if out[i][1] and "post-compact recovery" in t:
        x=re.sub(r"\d+","N",t.split("post-compact recovery:")[1][:60]); h[x]+=1
print(sum(h.values()),h.most_common(6))
