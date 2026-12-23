import pickle,re,datetime
C,ids,inp,out,T=pickle.load(open("s327.pkl","rb"))
ep=lambda s: datetime.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
for i in sorted(inp,key=lambda i:inp[i][3]):
    d=ep(out[i][2])-ep(inp[i][3])
    if d>110 and inp[i][0]!="AskUserQuestion": print(int(d),inp[i][3][:19],inp[i][0][:8],re.sub(r"\s+"," ",str(inp[i][1].get("command") or inp[i][1].get("code") or ""))[:110])
print("---")
for i in inp:
    d=ep(out[i][2])-ep(inp[i][3])
    if 119<d<130: print(int(d), repr(re.sub(r"\s+"," ",out[i][0])[:100]), "|", repr(re.sub(r"\s+"," ",out[i][0])[-90:]))
