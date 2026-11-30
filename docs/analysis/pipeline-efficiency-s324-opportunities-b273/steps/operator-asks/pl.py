import json,re
rx=re.compile(r"[\w./-]+\.(?:md|py|ts|sh|json|yml|yaml|jsx|js|tsx):\d+")
def txt(o): return " ".join((q.get("question") or "") for q in o["qs"])
c=lambda **k:k
res={}
for sp,lo in ((323,"2026-11-13T08:00:00Z"),(324,"2026-11-20T00:00:00Z")):
    n=h=0; hits=[]
    for l in open("asks.jsonl"):
        o=json.loads(l)
        if o["kind"]!="ask" or o["sprint"]!=sp or o["start"]<lo: continue
        n+=1
        if rx.search(txt(o)): h+=1; hits.append(o["start"][5:16])
    print(sp,"asks",n,"with a path:line locator in question text",h,hits[:20])
