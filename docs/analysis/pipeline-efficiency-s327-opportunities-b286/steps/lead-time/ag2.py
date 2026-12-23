import pickle,re,collections,os
C,ids,inp,out,T=pickle.load(open("s327.pkl","rb"))
ref=sorted([i for i in inp if inp[i][0]=="Agent" and out[i][1] and "Deliverable" in out[i][0]], key=lambda i: inp[i][3])
stub=[i for i in ref if re.match(r"\s*Read \S+\.brief", inp[i][1].get("prompt",""))]
print("refused",len(ref),"stub prompts",len(stub))
st=collections.Counter()
for i in stub:
    p=re.match(r"\s*Read (\S+\.brief)", inp[i][1]["prompt"]).group(1)
    if os.path.exists(p):
        t=open(p,errors="replace").read(); st["brief has Deliverable" if re.search(r"^Deliverable:",t,re.M) else "no line"]+=1
    else: st["missing file"]+=1
print(st)
# same description later succeeded
ok={ (inp[i][1].get("prompt"),) for i in inp if inp[i][0]=="Agent" and not out[i][1]}
print("same stub later accepted unchanged", sum((inp[i][1].get("prompt"),) in ok for i in stub))
x=[i for i in ref if i not in stub]; print(collections.Counter((inp[i][1].get("prompt","")[:60]) for i in x).most_common(5))
sz=[]
for i in stub:
    p=re.match(r"\s*Read (\S+\.brief)", inp[i][1]["prompt"]).group(1)
    if os.path.exists(p): sz.append((os.path.getsize(p), inp[i][3][:19], p[-45:]))
print(sorted(sz)[-6:], [s for s,_,_ in sorted(sz)][:16])
