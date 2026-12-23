import csv,pickle,collections
calls=pickle.load(open("lib.pkl","rb"))[0]
r=list(csv.DictReader(open("../out/steps.csv")))
for sp in ("325","327"):
    x=[k for k in r[0] if k.startswith("lead")]
    tot={k:sum(float(q[k] or 0) for q in r if q["sprint"]==sp) for k in x}
    print(sp,{k:round(v/1e6,2) for k,v in tot.items() if v and not k.startswith("lead_min")})
    u=[sum(c["uu"][j] for c in calls.values() if c["s"]==int(sp))/1e6 for j in range(4)]
    print(" usage in/cw/cr/out M",[round(v,1) for v in u])
