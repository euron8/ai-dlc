import json,collections
ev=[json.loads(l) for l in open("ex/oplog.jsonl")]
c=collections.Counter();d=collections.Counter()
for e in ev:
    if e["sprint"]!=324: continue
    c[(e["sess"][:6],e["step"])]+=e["gap"]
    d[e["iso"][:10]]+=e["gap"]
print([(k,round(v/3600,1)) for k,v in c.most_common(5)])
print([(k,round(v/3600,1)) for k,v in sorted(d.items(),key=lambda x:-x[1])[:5]])
