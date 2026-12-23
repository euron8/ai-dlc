import re,difflib,collections,os
d='/Users/n8/git/graph/_bmad-output/planning-artifacts/s327/'
def shas(n):
    t=open(d+n+'.md').read()
    v=re.findall(r'^artifact_sha:\s*(.*)$',t,re.M)[-1]
    return dict((p.replace('=','@').split('@')) for p in v.split())
def snap(h):
    p=d+'adversarial-snapshots/'+h
    return open(p,'rb').read() if os.path.exists(p) else None
for prev,cur in [('stories-adversarial-p1','stories-adversarial-p3'),('stories-adversarial-p5','stories-adversarial-p6'),('stories-adversarial-p6','stories-adversarial-p7'),('requirements-adversarial-p1','requirements-adversarial-p2'),('requirements-adversarial-p2','requirements-adversarial-p3'),('requirements-adversarial-p3','requirements-adversarial-p4'),('requirements-adversarial-p4','requirements-adversarial-p5'),('requirements-adversarial-p6','requirements-adversarial-p7'),('architecture-adversarial-p1','architecture-adversarial-p2'),('architecture-adversarial-p2','architecture-adversarial-p3')]:
    A,B=shas(prev),shas(cur)
    print('==',cur)
    over=[]
    for s in B:
        a,b=snap(A.get(s,'x')),snap(B[s])
        if a is None or b is None: print(' nosnap',s[:30]); continue
        if a==b: continue
        have=collections.Counter(a.splitlines(True)); ch=0
        for l in b.splitlines(True):
            if have[l]>0: have[l]-=1
            else: ch+=len(l)
        # word-level share
        aw=re.findall(rb'\S+\s*',a); bw=re.findall(rb'\S+\s*',b)
        sm=difflib.SequenceMatcher(None,aw,bw,autojunk=False)
        wc=sum(sum(map(len,bw[j1:j2])) for t,i1,i2,j1,j2 in sm.get_opcodes() if t!='equal')
        print(f' {s[:45]:45} line-share {ch/len(b)*100:5.1f}%  word-share {wc/len(b)*100:5.1f}%')
    # MAJOR quotes: new vs old
    t=open(d+cur+'.md').read()
    blocks=re.split(r'^(?=#{2,4} |## Shard)',t,flags=re.M)
    for blk in blocks:
        m=re.match(r'### (F-\d+) *— *(MAJOR|CRITICAL)',blk)
        if not m: continue
        qs=re.findall(r'^quote: *(.*?)\s*$',blk,re.M)
        res=[]
        for q in qs:
            stem,span=q.split(':',1) if ':' in q else ('-',q)
            span=span[1:] if span.startswith(' ') else span
            if stem not in B: res.append((stem[:20],'UNK'));continue
            a,b=snap(A.get(stem,'x')),snap(B[stem])
            sp=span.encode()
            if a is None or b is None: res.append((stem[:20],'nosnap'));continue
            res.append((stem[:22],'NEW' if b.count(sp)==1 and a.count(sp)==0 else ('OLD' if a.count(sp) else 'UNJ')))
        print('  ',m.group(1),m.group(2),res)
