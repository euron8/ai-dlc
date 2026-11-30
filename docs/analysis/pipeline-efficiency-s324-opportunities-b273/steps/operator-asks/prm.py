import json
for l in open("asks.jsonl"):
    o=json.loads(l)
    if o["kind"]!="prompt" or o["sprint"]!=324: continue
    print(o["end"][5:16],o["sess"][:6],f"w={o['wait']/60:.0f}m",o["step"],"|",o["human"][:130].replace("\n"," "),"| lastA:",o["last_as"][-110:].replace("\n"," "))
