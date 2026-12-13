import json,re
R=[json.loads(l) for l in open("asks.jsonl")]
A=[r for r in R if r["kind"]=="ask"]
for n in (1,8,10,11,21,34,46,47,52,64,69):
    a=A[n-1]["ans"].replace("\n"," ")
    # print only the answer pieces: text after '"="'
    idx=[m.start() for m in re.finditer('"="',a)]
    print(n,[a[i+3:i+3+260] for i in idx])
