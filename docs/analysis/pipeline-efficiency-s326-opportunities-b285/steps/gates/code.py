import glob,re,collections
R='/Users/n8/git/graph/docs/reviews/'
for sp in (325,326):
    for f in sorted(glob.glob(R+f's{sp}/*.md')):
        n=f.split('/')[-1]
        if not re.match(r'\d+-\d+-(code-review|qa-validation)',n): continue
        t=open(f).read()
        for m in re.finditer(r'^.*Class\**:?\**\s*`?(CODE)\b.*$',t,re.M): 
            ctx=t[max(0,m.start()-300):m.start()].strip().split('\n')[-2:]
            print(sp,n,'|',' / '.join(c[:140] for c in ctx))
