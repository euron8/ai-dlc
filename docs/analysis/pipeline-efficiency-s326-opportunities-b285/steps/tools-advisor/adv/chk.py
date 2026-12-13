import glob,os,json,collections
R=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/")
eq=ne=0; seen=set(); adv_in_top=0
for p in glob.glob(R+"*/subagents/*.jsonl")[:4000]:
    for l in open(p,errors="replace"):
        if "advisor_message" not in l: continue
        r=json.loads(l); m=r.get("message") or {}
        if m.get("id") in seen: continue
        seen.add(m.get("id")); u=m["usage"]; it=u["iterations"]
        mi=sum(i["input_tokens"]+i["cache_read_input_tokens"]+i["cache_creation_input_tokens"] for i in it if i["type"]=="message")
        ai=sum(i["input_tokens"] for i in it if i["type"]=="advisor_message")
        top=u["input_tokens"]+u["cache_read_input_tokens"]+u["cache_creation_input_tokens"]
        if top==mi: eq+=1
        else: ne+=1
        if ai and top==mi+ai: adv_in_top+=1
    if len(seen)>=400: break
print("records",len(seen),"top==sum(message iterations)",eq,"differs",ne,"top includes advisor input",adv_in_top)
