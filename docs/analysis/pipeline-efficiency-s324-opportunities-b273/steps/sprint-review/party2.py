import subprocess,re
R='53f4d670b';A='_bmad-output/implementation-artifacts/s324'
def show(p): return subprocess.run(['git','-C','/Users/n8/git/graph','show',f'{R}:{p}'],capture_output=True,text=True).stdout
f=show(A+'/sprint-review-party-findings.md')
for l in f.splitlines():
    m=re.match(r'\| sprint-review-([a-z]+)-(\w+)\.md \| (F-\d+) \| (major|important|medium) \| (.*?) \| (.*?) \| (yes|no) \|',l)
    if m: print(m.group(1),m.group(2),m.group(3),m.group(4),'|',m.group(5)[:70],'|',m.group(6)[:110])
