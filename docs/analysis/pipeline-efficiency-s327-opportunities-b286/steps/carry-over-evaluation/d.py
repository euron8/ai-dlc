import re,shlex,os,glob
root='/Users/n8/git/graph'
hits=[]
for base in ['_bmad-output','docs']:
    for dp,dn,fn in os.walk(os.path.join(root,base)):
        for f in fn:
            if not f.endswith('.md'): continue
            p=os.path.join(dp,f);infence=False
            for i,l in enumerate(open(p,errors='replace'),1):
                if l.startswith('```derived'): infence=True;continue
                if l.startswith('```'): infence=False;continue
                if infence and l.startswith('$ '):
                    try: tk=shlex.split(l[2:])
                    except ValueError: tk=l[2:].split()
                    for t in tk:
                        if t.rstrip('/') in('.','./.','') or os.path.normpath(os.path.join(root,t))==root and t:
                            if not t.startswith('-') and t: hits.append((os.path.relpath(p,root),i,t,l.strip()[:200]))
print(len(hits))
for h in hits[:6]: print(h)
