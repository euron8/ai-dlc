import pickle,re,collections
C,ids,inp,out,T=pickle.load(open("s327.pkl","rb"))
A=[i for i in inp if inp[i][0]=="Agent"]
def form(p):
    s=[]
    if re.search(r"^Deliverable:",p,re.M): s.append("Deliverable")
    if re.search(r"^Brief:",p,re.M): s.append("Brief:")
    if "do exactly what it says" in p: s.append("do-exactly")
    return "+".join(s) or "neither"
c=collections.Counter(); l=collections.defaultdict(list)
for i in A:
    k=(form(inp[i][1].get("prompt","")), out[i][1]); c[k]+=1; l[k].append(len(inp[i][1].get("prompt","")))
for k,v in c.most_common(): print(k,v,"med prompt chars",sorted(l[k])[len(l[k])//2])
print("Agent prompt chars total", sum(len(inp[i][1].get("prompt","")) for i in A))
