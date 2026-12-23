import pickle,re,collections
C,ids,inp,out,T=pickle.load(open("s327.pkl","rb"))
ref=[i for i in inp if inp[i][0]=="Agent" and out[i][1] and "Deliverable" in out[i][0]]
print("n",len(ref), collections.Counter(inp[i][3][:10] for i in ref))
print(collections.Counter(inp[i][1].get("subagent_type") for i in ref))
print(collections.Counter("has-Deliverable-word" if "Deliverable" in inp[i][1].get("prompt","") else "none" for i in ref))
p=inp[ref[0]][1].get("prompt","")
print(len(p)); print(p[:600].replace("\n","\\n")); print(out[ref[0]][0][:700].replace("\n"," "))
o=[i for i in inp if inp[i][0]=="Agent" and out[i][1]]
print(collections.Counter(("Deliverable" if "Deliverable" in out[i][0] else "recovery" if "post-compact" in out[i][0] else "other") for i in o))
