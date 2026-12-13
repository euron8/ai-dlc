import subprocess,re,collections,sys
G='/Users/n8/git/graph'
def sh(*a): return subprocess.run(['git','-C',G]+list(a),capture_output=True,text=True).stdout
for s in (325,326):
    files=[f for f in sh('ls-tree','-r','--name-only','main','_bmad-output/party-mode/s%d'%s).split('\n') if 'sprint-review-' in f]
    sev=collections.Counter(); byrole=collections.defaultdict(collections.Counter); tot=0; nonempty=0; cross=collections.Counter()
    for f in files:
        t=sh('show','main:'+f)
        role=f.split('sprint-review-')[1].split('-')[0]
        hs=re.findall(r'^## F-\d+ \((\w+)\)',t,re.M)
        m=re.search(r'findings=(\d+)',t.strip().split('\n')[-1])
        n=int(m.group(1)) if m else None
        for h in hs: sev[h]+=1; byrole[role][h]+=1
        if hs: nonempty+=1
        tot+=len(hs)
    print('s',s,'files',len(files),'files with findings',nonempty,'findings',tot,dict(sev))
    for r,c in sorted(byrole.items()): print('  ',r,dict(c))
