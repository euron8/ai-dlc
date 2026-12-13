import subprocess,re,sys
G='/Users/n8/git/graph'
def sh(*a): return subprocess.run(['git','-C',G]+list(a),capture_output=True,text=True).stdout
for sp,ref in (('s323','a9b015557'),('s324','4a66b7ce2'),('s325','c9ea0c40a'),('s326','afec3a889')):
    files=[f for f in sh('ls-tree','--name-only',ref,'_bmad-output/planning-artifacts/%s/stories/'%sp).split() if f.endswith('.md')]
    nac=0;nb=0;per=[]
    for f in files:
        t=sh('show',ref+':'+f); nb+=len(t.encode())
        m=re.search(r'^## Acceptance Criteria\n(.*?)(?=^## )',t,re.S|re.M)
        n=len(re.findall(r'^(?:\d+\.|\*\*AC\d+|- \*\*AC\d+|AC\d+)',m.group(1),re.M)) if m else -1
        per.append(n); nac+=max(n,0)
    print(sp,ref,'stories',len(files),'ACs',nac,'bytes',nb,per)
