import subprocess,re
G='/Users/n8/git/graph'
def g(*a): return subprocess.run(['git','-C',G,*a],capture_output=True,text=True).stdout
B='ai-dlc/carry-over/epic-fvs-closeout';P='_bmad-output/planning-artifacts/s327/shards/'
for p in (2,3):
    fs=[f for f in g('ls-tree','--name-only',B,P+'stories-p%d/'%p).split()]
    c={'CRITICAL':0,'MAJOR':0,'MINOR':0};n=0
    for f in fs:
        t=g('show',B+':'+f)
        for l in t.split('\n'):
            m=re.match(r'^#+ .*?\b(CRITICAL|MAJOR|MINOR)\b',l)
            if m: c[m.group(1)]+=1
    print(p,len(fs),c)
