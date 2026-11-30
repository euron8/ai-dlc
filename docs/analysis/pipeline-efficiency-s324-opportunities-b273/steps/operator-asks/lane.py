import json,re
for l in open("asks.jsonl"):
    o=json.loads(l)
    if o["kind"]!="ask": continue
    if o["sprint"]==323 and o["start"]<"2026-11-13T08:00:00Z": continue
    if o["sprint"]!=324 and o["sprint"]!=323: continue
    t=" ".join((q.get("question") or "")+" "+" ".join((x.get("description") or "")+" "+x.get("label","") for x in q.get("options",[])) for q in o["qs"])
    ms=[m for m in re.finditer(r"\blanes?\b",t,re.I)]
    if o["sprint"]==323: print("s323",o["start"][5:16],len(ms)); continue
    if ms:
        m=ms[0]; print("s324",o["start"][5:16],round(o["wait"]/60),"|",re.sub(r"\s+"," ",t[max(0,m.start()-110):m.end()+90]))
