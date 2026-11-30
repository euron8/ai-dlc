import subprocess,re,collections
G='/Users/n8/git/graph'
B='_bmad-output/planning-artifacts/s324/'
def show(f): return subprocess.run(['git','-C',G,'show','HEAD:'+f],capture_output=True,text=True).stdout
for f in ['carry-over-evaluation-party-repair-p1.md','carry-over-evaluation-party-serial-repair-p1.md','coe-serial-repair-p1.md','coe-elicitation-repair-p1.md','coe-elicitation-serial-repair-p1.md','coe-repair-p1.md','coe-serial-repair-p1.md','coe-repair-p2.md']:
    t=show(B+f)
    if not t: print(f,'MISSING'); continue
    dis=collections.Counter(re.findall(r'^- disposition:\s*([\w\-]+)',t,re.M))
    heads=collections.Counter(re.findall(r'^###\s+(?:Finding\s+)?F-[\w.\-]+\s+—\s+(\w+)',t,re.M))
    print(f,len(t),dict(dis),dict(heads))
