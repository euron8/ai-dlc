import subprocess,re
def git(*a): return subprocess.run(['git','-C','/Users/n8/git/graph',*a],capture_output=True,text=True,errors='replace').stdout
rows="""REQ p1 57ce15147
REQ p2 1243f8ebc
REQ p3 10e9c49ac
REQ p3cap 955ee5908
REQ p4(CUT) 0e61ad248
REQ p5 fcaf8ca90
REQ p6 e65070b40
REQ p7 191f53c61
ARCH p1 094b92f38 a29ef4d5d
ARCH p2 fc4967980
ARCH p3 e807046a8
CE p1 ba1000564
CE p2 54034fa89
ST p1 f0b1e1b9d
ST p3 157d74679 b0043bbcf 890492ba5
ST p4 7f15e532c
ST p5 24e40f2b1 0bb33e70e
ST p6 24f3e51c2
ST p7 b93676f07"""
docpat=re.compile(r'(prd\.md|SPEC\.md|specs/.*\.md|planning-artifacts/s327/stories/.*\.md|docs/architecture\.md|docs/adr/.*|carry-over-evaluation\.md|epics/.*\.md)$')
for l in rows.splitlines():
    a,b,*cs=l.split()
    files={};add=rem=0;rec=0
    for c in cs:
        for ln in git('show','--numstat','--format=',c).splitlines():
            x,y,f=ln.split('\t')
            diff=git('show','--format=','-U0',c,'--',f)
            ab=sum(len(z) -1 for z in diff.splitlines() if z.startswith('+') and not z.startswith('+++'))
            rb=sum(len(z)-1 for z in diff.splitlines() if z.startswith('-') and not z.startswith('---'))
            if docpat.search(f):
                files[f]=1; add+=ab; rem+=rb
            else: rec+=ab
    print(a,b,'docfiles',len(files),'changed-lines bytes +%d -%d net %d'%(add,rem,add-rem),'| non-doc bytes added',rec)
