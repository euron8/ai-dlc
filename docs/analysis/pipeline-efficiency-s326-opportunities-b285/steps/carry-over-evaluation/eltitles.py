import subprocess,re
G='/Users/n8/git/graph'
def show(f): return subprocess.run(['git','-C',G,'show','afec3a889:'+f],capture_output=True,text=True).stdout
B='_bmad-output/planning-artifacts/s325/shards/coe-elicitation/'
n=0;stale=0
for x in list('12345678')+['cross']:
    for l in show(B+x+'.md').split('\n'):
        m=re.match(r'^#{2,4}\s+(F-[\w.\-]+)\s*(?:—|\()\s*(MAJOR|CRITICAL|major|critical)\)?\s*(?:—)?\s*(.*)',l)
        if m:
            n+=1; t=m.group(3)
            s=bool(re.search(r"D-S325|operator'?s? (answer|decision)|still (shows|presents|lists|reads|says|calls|treats)|predates|stale|undecided|open decision|as open|unresolved",t,re.I))
            stale+=s; print(x[:5],m.group(1),m.group(2)[:4],'STALE' if s else '     ',t[:150])
print(n,stale)
