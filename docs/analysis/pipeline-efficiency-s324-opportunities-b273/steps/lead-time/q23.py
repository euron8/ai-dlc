import pickle,collections
calls,ivs,res,comps,flows,order=pickle.load(open("lib.pkl","rb"))
c=collections.Counter(x["u"][:8] for x in comps if not x.get("cs") and x["s"]==324)
print(sum(c.values()),dict(c.most_common(4)),len(c))
