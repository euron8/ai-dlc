import json, re, collections
D="/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-asks.hxydSK"
ev=[json.loads(l) for l in open(D+"/ex/oplog.jsonl")]
units=[json.loads(l) for l in open(D+"/ex/units.jsonl")]
bucket={}
for u in units:
    if u["kind"]=="lead": bucket[u["sess"]]="pipeline" if any(k.split("|",1)[0]!="pre-step" for k in (u.get("tok") or {})) else "not-pipeline"
pr={}
for l in open(D+"/asks.jsonl"):
    o=json.loads(l)
    if o["kind"]=="prompt": pr[(o["sess"],o["end"])]=o
hum=[e for e in ev if e["sprint"]==324 and e["cls"]=="human"]
m=0;nud=collections.Counter();tx=[]
rx=re.compile(r"^\W*(eta|done|status|you stalled|stalled|\?|update|progress|hello|hey)\W*$",re.I)
for e in hum:
    p=pr.get((e["sess"][:8],e["iso"]))
    if not p: continue
    m+=1
    h=p["human"].strip()
    if rx.match(h): nud[bucket[e["sess"]]]+=e["gap"]; tx.append((round(e["gap"]/60),h[:20],e["sess"][:6],bucket[e["sess"]]))
print("human events",len(hum),"joined to prompt text",m)
print("status-nudge prompts (eta?/done?/status?/you stalled) min by bucket",{k:round(v/60,1) for k,v in nud.items()},tx)
# asks with err
n=0
for l in open(D+"/asks.jsonl"):
    o=json.loads(l)
    if o["kind"]=="ask" and o["sprint"]==324 and o["err"]: n+=1
print("s324 asks with is_error tool_result:",n)
