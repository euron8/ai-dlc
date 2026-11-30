import re, glob, os, sys
G='/Users/n8/git/graph'
sp=sys.argv[1]
for f in sorted(glob.glob(f'{G}/docs/reviews/s{sp}/*.md')):
    b=os.path.basename(f)
    m=re.match(r'(.+?)-(code-review|qa-validation)(?:-p(\d+))?\.md$',b)
    if not m: continue
    txt=open(f,errors='replace').read()
    vm=re.search(r'^## Verdict\s*\n+\s*([A-Z_]+)',txt,re.M) or re.search(r'^Verdict:\s*([A-Z_]+)',txt,re.M)
    lines=txt.split('\n'); sev=None; out=[]
    for i,l in enumerate(lines):
        h=re.match(r'### (Critical|Important|Suggestions?)',l)
        if h: sev=h.group(1)[0]; continue
        if re.match(r'## ',l) and not l.startswith('## Shard') and not re.match(r'## Findings',l): sev=None
        if l.startswith('#### ') and sev in ('C','I'):
            c=''
            for j in range(i+1,min(i+4,len(lines))):
                mm=re.match(r'Class:\s*(\w+)',lines[j])
                if mm: c=mm.group(1); break
            out.append(f'   {sev} {c:11s} {l[5:130]}')
    print(b, vm.group(1) if vm else '?')
    for o in out: print(o)
