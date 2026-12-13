import glob,re,collections
R='/Users/n8/git/graph/docs/reviews/'
for sp in (324,325,326):
    pc=collections.defaultdict(collections.Counter); ver=collections.Counter(); tot=collections.Counter()
    for f in sorted(glob.glob(R+f's{sp}/*-(code-review|qa-validation)*.md'.replace('(code-review|qa-validation)','*'))):
        n=f.split('/')[-1]
        m=re.match(r'(\d+-\d+)-(code-review|qa-validation)(?:-p(\d+))?\.md$',n)
        if not m: continue
        t=open(f).read()
        v=re.search(r'## Verdict\s*\n+\**\s*([A-Z_ ]+)',t)
        v=v.group(1).strip() if v else '?'
        p=int(m.group(3) or 1)
        cls=re.findall(r'^\s*[-*]?\s*\**Class\**:?\**\s*`?([A-Za-z-]+)',t,re.M)
        kind='g1' if m.group(2)=='code-review' else 'g2'
        ver[(kind,p==1,v)]+=1
        if p==1:
            for c in cls: pc[kind][c.upper()]+=1
        tot[kind]+=len(cls)
    print('s',sp,'verdict by (gate,pass1?,verdict):',dict(ver))
    print('  pass-1 Class lines',{k:dict(v) for k,v in pc.items()},'all-pass class lines',dict(tot))
