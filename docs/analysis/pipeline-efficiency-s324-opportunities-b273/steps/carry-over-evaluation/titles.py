import subprocess,re,sys
G='/Users/n8/git/graph'
B='_bmad-output/planning-artifacts/s324/'
def show(f): return subprocess.run(['git','-C',G,'show','HEAD:'+f],capture_output=True,text=True).stdout
which=sys.argv[1]
fl={'p1':[B+'shards/coe-p1/%s.md'%x for x in list('1234567')+['cross']],'p2':[B+'coe-adversarial-p2.md'],'el':[B+'shards/coe-elicitation/%s.md'%x for x in list('1234567')+['cross']]}[which]
for f in fl:
    for l in show(f).split('\n'):
        m=re.match(r'^#{2,4}\s+(F-[\w.\-]+)\s+—\s+(MAJOR|CRITICAL)\s+—\s+(.*)',l)
        if m: print(f.split('/')[-1][:5],m.group(1),m.group(2)[:3],m.group(3)[:150])
