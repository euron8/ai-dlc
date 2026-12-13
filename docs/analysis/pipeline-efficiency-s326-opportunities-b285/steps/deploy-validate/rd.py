import sys,re,collections
f,t0,t1=sys.argv[1:4]
c=collections.Counter(); chunks=collections.defaultdict(int)
for l in open(f):
    p=l.rstrip("\n").split("\t")
    if len(p)<7 or not(t0<=p[0]<=t1) or p[3]!='Read' or p[2]=='-1': continue
    m=re.search(r'"file_path": ?"([^"]+)"',p[5])
    if not m: continue
    fn=m.group(1).split('/.claude/skills/ai-dlc/')[-1]
    if 'deploy-validate' in fn or 'steps-domain' in fn or 'deploy-protocol' in fn or 'retro' in fn:
        c[fn]+=1
        lim=re.search(r'"limit": ?(\d+)',p[5]); chunks[fn]+= int(lim.group(1)) if lim else 0
for k,v in c.most_common(): print(v,chunks[k],k)
