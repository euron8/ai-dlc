import subprocess, re, collections
G='/Users/n8/git/graph'; P='_bmad-output/planning-artifacts/s327'
def g(*a): return subprocess.run(['git','-C',G,*a],capture_output=True,text=True,check=True).stdout
files=[f for f in g('ls-tree','--name-only','1c4c1d743',P+'/stories/').split('\n') if f.endswith('.md')]
def acs(text):
    d={}
    for l in text.split('\n'):
        m=re.match(r'\s*- \*\*(AC[0-9]+[a-z]?)\b',l)
        if m: d[m.group(1)]=l
    return d
def head(f): return g('show','ai-dlc/carry-over/epic-fvs-closeout:'+f)
tot=collections.Counter()
for f in files:
    a=acs(g('show','1c4c1d743:'+f)); b=acs(head(f))
    ch=[k for k in a if k in b and a[k]!=b[k]]; rm=[k for k in a if k not in b]; ad=[k for k in b if k not in a]
    tot.update(at_strategy=len(a),changed=len(ch),removed=len(rm),added=len(ad))
    old=g('show','1c4c1d743:'+f); new=head(f)
    print(f.split('/')[-1][6:9], len(a),len(ch),len(rm),len(ad), len(old), len(new))
print(dict(tot), len(files))
ts=head(P+'/test-strategy.md')
rows=re.findall(r'^\| *(ST327-[^ |]+) *\|',ts,re.M)
print('strategy rows',len(rows),'distinct',len(set(rows)),'bytes',len(ts.encode()))
