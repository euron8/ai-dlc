import json,collections,sys
C=collections.Counter(); ex={}
for l in open("/private/tmp/claude-501/s/585330788598/scratchpad/out/hooks.jsonl"):
    r=json.loads(l)
    s=json.dumps(r)
    for k in ("ask-shape","standing-rulings","ai-dlc-continue","ai-dlc-acknowledge"):
        if k in s:
            C[(k,r.get("att"),r.get("kind"))]+=1; ex.setdefault(k,r)
for k,v in sorted(C.items()): print(k,v)
for k,v in ex.items(): print(k,json.dumps(v)[:400])
