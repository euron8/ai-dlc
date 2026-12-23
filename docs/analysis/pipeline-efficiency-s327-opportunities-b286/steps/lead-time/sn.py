import pickle,re,collections
C,ids,inp,out,T=pickle.load(open("s327.pkl","rb"))
V=[i for i in inp if "snapshot-update.sh" in inp[i][1].get("command","")]
ops=collections.Counter(); ref=collections.Counter(); combined=0
for i in V:
    c=inp[i][1]["command"]
    o=re.findall(r"snapshot-update\.sh[^\n;|&]*?(--[a-z][\w-]*)",c)
    ops[o[0] if o else "?"]+=1
    t=out[i][0]
    if re.search(r"snapshot-update: (REFUSED|refused)",t):
        ref["budget" if "budget" in t else "stamp" if "stamp" in t else "existing-row" if "existing row" in t else "shape" if "shape above" in t else "unknown-arg" if "unknown argument" in t else "other"]+=1
    if len(re.findall(r"\.sh\b",c))>1: combined+=1
print(len(V),"ops",ops.most_common(12)); print("refused",sum(ref.values()),ref.most_common()); print("combined with another script",combined)
print("model+tool s", round(sum(sum(T.get(ids[i],[0,0,0])) for i in V)))
# validators after join
J=[i for i in inp if re.search(r"(join-remediator-shards|merge-adversarial-shards|validate-adversarial-convergence|verdict|validate-artifact-derivations)\.sh",inp[i][1].get("command",""))]
h=collections.Counter()
for i in J:
    c=inp[i][1]["command"]
    for s in set(re.findall(r"([\w-]+)\.sh",c)): h[s]+=1
print(len(J),h.most_common(10))
print("--help calls", sum(1 for i in inp if re.search(r"\.sh[^\n;|&]* (--help|-h)\b",inp[i][1].get("command",""))), "script-source reads", sum(1 for i in inp if inp[i][0]=="Read" and "/scripts/ai-dlc/" in str(inp[i][1].get("file_path"))), "grep of scripts/hooks", sum(1 for i in inp if inp[i][0]=="Bash" and re.search(r"\b(grep|sed|awk|head|cat)\b[^|;]*(scripts/ai-dlc/|\.claude/hooks/)",inp[i][1].get("command",""))))
q=[i for i in inp if (re.search(r"\.sh[^\n;|&]* (--help|-h)\b",inp[i][1].get("command","")) or (inp[i][0]=="Read" and "/scripts/ai-dlc/" in str(inp[i][1].get("file_path"))) or (inp[i][0]=="Bash" and re.search(r"\b(grep|sed|awk|head|cat)\b[^|;]*(scripts/ai-dlc/|\.claude/hooks/)",inp[i][1].get("command",""))))]
m=set(ids[i] for i in q); print("engine-source/help calls",len(q),"msgs",len(m),"h %.2f"%(sum(sum(T.get(x,[0,0,0])) for x in m)/3600), "bytes KB", round(sum(len(out[i][0]) for i in q)/1e3))
g=collections.Counter()
for i in q:
    for s in set(re.findall(r"([\w-]+)\.sh", inp[i][1].get("command","")+str(inp[i][1].get("file_path")))): g[s]+=1
print(g.most_common(10))
