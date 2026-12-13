import json
T=json.load(open("table.json"))
P={1,14,17,18,19,20,32,33,49,51}
lab={"route-fresh-start":"route","carry-over-evaluation":"co-eval","gate-validation[carry-over-evaluation]":"g[co-eval]","requirements":"req","architecture":"arch","gate-validation[architecture]":"g[arch]","stories-test-strategy":"stories","gate-validation[stories-test-strategy]":"g[stories]","implementation":"impl","gate-validation[implementation]":"g[impl]","deploy-validate":"deploy","bug-investigation":"bug","gate-validation[bug-investigation]":"g[bug]","gate-validation[sprint-review]":"g[review]","gate-validation[retro]":"g[retro]"}
out=[]
tm=0
for n,s,st,step,w,c,tag,rec in T:
    pr="Y" if n in P else ("rec-but-excl" if rec=="Y" else ("no-rec" if c=="D" else ("-" )))
    if c=="E" and w==0: pr="-"
    out.append(f"{n}|{st}Z|{lab.get(step,step)}|{w}|{c}|{pr}")
    if n in P: tm+=w
open("table.txt","w").write("\n".join(out))
print(len(out),"eligible min",round(sum(r[4] for r in T if r[0] in P and r[1]==325),1),round(sum(r[4] for r in T if r[0] in P and r[1]==326),1))
