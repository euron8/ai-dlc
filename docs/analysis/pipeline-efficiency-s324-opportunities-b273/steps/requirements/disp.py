import re,collections,sys
A='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-requirements.Ipklyn/art/'
for f in ['requirements-party-repair','requirements-party-serial-repair-p1','requirements-elicitation-repair','requirements-elicitation-serial-repair-p1','requirements-repair-p1','requirements-serial-repair-p1','requirements-repair-p2']:
    t=open(A+f+'.md').read().split('\n')
    cnt=collections.Counter();srcs=set()
    cur=None
    for l in t:
        m=re.match(r'^### (\S+?)(?: \(\w\))? — (CRITICAL|MAJOR|MINOR|NOTE)',l)
        if m: cur=m.group(2);key=m.group(1);continue
        m2=re.match(r'^### (\S+)',l)
        if m2 and not m: cur=None
        m=re.match(r'^- disposition: (\w[\w-]*)',l)
        if m and cur:
            cnt[(cur,m.group(1))]+=1
    print(f,dict(cnt))
