import json,glob,os,collections,re
ROOT=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
R=[json.loads(l) for l in open("calls.jsonl")]
Y=[r for r in R if r["sprint"]==325 and r["kind"]=="lead" and r["tool"]=="Yield"]
ses=collections.Counter(r["unit"] for r in Y); print(ses)
# for each Yield, find the notification text that follows (the user line after result)
want={r["ts"] for r in Y}
cat=collections.Counter(); ex={}
for u in ses:
    lines=[json.loads(l) for l in open(f"{ROOT}/{u}.jsonl",errors="replace") if '"timestamp"' in l]
    for i,r in enumerate(lines):
        if r.get("type")=="assistant":
            for c in r["message"].get("content") or []:
                if isinstance(c,dict) and c.get("type")=="tool_use" and c["name"]=="Yield" and r["timestamp"] in want:
                    # result line
                    txt=""
                    for j in range(i+1,min(i+6,len(lines))):
                        m=lines[j].get("message",{}).get("content")
                        s=json.dumps(m)
                        if "The wait has ended" in s:
                            txt=s; 
                            # include following lines
                            nxt=json.dumps(lines[j+1].get("message",{}).get("content"))[:400] if j+1<len(lines) else ""
                            txt=s[:600]+" || "+nxt
                            break
                    k=re.sub(r"[0-9a-f]{8,}|\d+","N",txt)[:160]
                    cat[k]+=1; ex.setdefault(k,(r["timestamp"],txt[:700]))
for k,v in cat.most_common(8): print(v,ex[k][0],ex[k][1][:700]); print()
