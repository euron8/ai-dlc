import json,sys,re
sys.path.insert(0,"/Users/n8/git/ai-dlc-wt-273-efficiency/docs/analysis/pipeline-efficiency-s323-opportunities-b261/scripts/asks")
from ans import kind
n=0
for l in open("asks.jsonl"):
    o=json.loads(l)
    if o["sprint"]!=324: continue
    if o["kind"]=="ask":
        n+=1
        print(f"#{n} {o['start'][5:16]} {o['sess'][:6]} w={o['wait']/60:.0f}m step={o['step']}")
        for q in o["qs"]:
            k,c=kind(q,o["ans"])
            labs=[(x.get('label') or '')[:50] for x in q.get('options',[])]
            print(f"   Q[{q.get('header')}] {(q.get('question') or '')[:230]!r}")
            print(f"   opts={labs} -> {k}: {(c or '')[:120]!r}")
        if o["err"]: print("   ERR", o["ans"][:150])
        print("   n5:", " | ".join(x[:60] for x in o["next5"][:3]))
