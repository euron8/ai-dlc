import pickle,re,collections
C,ids,inp,out,T=pickle.load(open("s327.pkl","rb"))
CL,span,ref,bym=pickle.load(open("cls.pkl","rb"))
g=collections.defaultdict(lambda:[0,0.0,0])
for m in C:
    if CL[m]!="b reading deliverables/subject" or not bym[m]: continue
    i=bym[m][0]; a=inp[i][1]; c=str(a.get("command") or a.get("code") or a.get("file_path") or a.get("queries") or "")
    k=("finding/repair records (adversarial|repair|resolution|party|elicitation)" if re.search(r"adversar|repair|resolution|party|elicit",c) else
       "rounds/shards listing" if re.search(r"rounds/|shards/",c) else
       "planning docs (prd|arch|stories|epics|SPEC)" if re.search(r"prd|architecture|stor|epic|SPEC|carry-over",c) else
       "task .output" if ".output" in c else "other _bmad-output/docs")
    g[k][0]+=1; g[k][1]+=sum(T.get(m,[0,0,0]))/3600; g[k][2]+=len(out[i][0])
for k,v in g.items(): print(k,"calls",v[0],"h %.2f"%v[1],"KB",v[2]//1000)
