import pickle,re,collections
C,ids,inp,out,T=pickle.load(open("s327.pkl","rb"))
for i in sorted(inp,key=lambda i:inp[i][3]):
    c=inp[i][1].get("command","")
    if "gen-round-briefs" in c and "requirements-p6" in out[i][0] and not out[i][1]:
        print(inp[i][3], c[:300]); print(out[i][0][:700]); break
print("=== success outputs")
n=0
for i in sorted(inp,key=lambda i:inp[i][3]):
    c=inp[i][1].get("command","")
    if re.search(r"gen-round-briefs\.sh[^|]*--round", c) and not out[i][1] and inp[i][3][:10] in ("2026-12-15","2026-12-13"):
        print(inp[i][3], out[i][0][:500].replace("\n"," / ")); n+=1
        if n>=3: break
