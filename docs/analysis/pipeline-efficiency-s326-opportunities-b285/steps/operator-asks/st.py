import csv,collections
C=collections.defaultdict(float)
for r in csv.DictReader(open("/private/tmp/claude-501/s/585330788598/scratchpad/out/steps.csv")):
    if r["sprint"] in("325","326"): C[(r["sprint"],r["bucket"])]+=float(r["op_wait_h"])
for k in sorted(C): print(k,round(C[k],2))
S=collections.defaultdict(float)
for r in csv.DictReader(open("/private/tmp/claude-501/s/585330788598/scratchpad/out/steps.csv")):
    if r["sprint"] in("325","326") and r["bucket"]!="ai-dlc-update": S[(r["sprint"],r["step"])]+=float(r["op_wait_h"])
for k in sorted(S,key=lambda k:-S[k]): 
    if S[k]>0.3: print(k,round(S[k],2))
