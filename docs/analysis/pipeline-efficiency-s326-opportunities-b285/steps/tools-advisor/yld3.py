import json,os,collections,re
ROOT=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
R=[json.loads(l) for l in open("calls.jsonl")]
Y=[r for r in R if r["sprint"]==325 and r["kind"]=="lead" and r["tool"]=="Yield"]
want={r["ts"]:r for r in Y}
cat=collections.Counter(); tot=collections.Counter(); ex={}
for u in {r["unit"] for r in Y}:
    lines=[json.loads(l) for l in open(f"{ROOT}/{u}.jsonl",errors="replace") if '"timestamp"' in l]
    for i,r in enumerate(lines):
        if r.get("type")=="assistant" and r["timestamp"] in want:
            if not any(isinstance(c,dict) and c.get("type")=="tool_use" and c["name"]=="Yield" for c in r["message"].get("content") or []): continue
            lat=want[r["timestamp"]]["lat"]
            why="?"
            for j in range(i+1,min(i+8,len(lines))):
                if lines[j].get("type")!="user": continue
                c=lines[j].get("message",{}).get("content")
                s=c if isinstance(c,str) else " ".join(x.get("text","") for x in c if isinstance(x,dict) and x.get("type")=="text")
                if s.strip():
                    why=re.sub(r"[0-9a-f]{8,}|\d+","N",s.strip())[:110]; break
            cat[why]+=1; tot[why]+=lat; ex.setdefault(why,s[:300] if why!="?" else "")
for k,v in tot.most_common(8): print(round(v),cat[k],"|",ex[k][:260].replace("\n"," "))
