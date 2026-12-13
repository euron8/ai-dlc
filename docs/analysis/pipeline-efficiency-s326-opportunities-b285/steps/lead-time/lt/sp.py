import json,collections,re,os
S="/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/"
n=collections.Counter(); roles=collections.defaultdict(collections.Counter)
for l in open(S+"spawns.jsonl"):
    r=json.loads(l); n[r["sprint"]]+=1; roles[r["sprint"]][r["role"]]+=1
for sp in (321,322,323,324): print(sp,"spawns",n[sp],dict(roles[sp].most_common(8)))
d="/Users/n8/git/graph/_bmad-output/implementation-artifacts/s324/"
st=set()
for f in os.listdir(d):
    m=re.match(r"(?:closing|dev|qa|cr|review)-(\d+-\d+)",f)
    if m: st.add(m.group(1))
print("s324 story ids from artifact filenames",len(st),sorted(st))
