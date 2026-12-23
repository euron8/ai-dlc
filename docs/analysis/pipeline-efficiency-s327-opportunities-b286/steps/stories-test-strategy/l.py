import subprocess,re,collections
G='/Users/n8/git/graph'
def g(*a): return subprocess.run(['git','-C',G,*a],capture_output=True,text=True,check=True).stdout
P='_bmad-output/planning-artifacts/s327/'
def chg(a,b): return [f.split('/')[-1][6:9] for f in g('diff','--name-only',a,b,'--',P+'stories/').split()]
pts={'p1':'45bf74b05~0','p1in':'508a821d0','p2in':'f0b1e1b9d','p3in':'13fd307ae','p4in':'92586c314','p5in':'650dbdd9e','p6in':'735a4e657','p7in':'be1e4728d','end':'b93676f07'}
seq=['p1in','p2in','p3in','p4in','p5in','p6in','p7in','end']
for a,b in zip(seq,seq[1:]):
    c=chg(pts[a],pts[b]); print('%s->%s changed stories %d: %s'%(a,b,len(c),c))
for p in range(1,8):
    try: t=g('show','ai-dlc/carry-over/epic-fvs-closeout:%sstories-adversarial-p%d.md'%(P,p))
    except Exception: print('p%d no record'%p); continue
    hd={k:re.findall(r'^%s:\s*(.*)$'%k,t,re.M)[:1] for k in ('verdict','findings_critical','findings_major','findings_major_underived','findings_major_repair_introduced','findings_minor')}
    print('p%d'%p,{k:(v[0] if v else '-') for k,v in hd.items()})
