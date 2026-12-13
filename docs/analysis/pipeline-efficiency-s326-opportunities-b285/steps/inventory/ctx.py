import re,sys
f,bl,pat=sys.argv[1:4]
t=open(f).read().split('\n')
cur=None;n=0
for i,l in enumerate(t,1):
    m=re.match(r'## (BL-\d+)',l)
    if m: cur=m.group(1)
    if cur==bl:
        for mm in re.finditer(pat,l):
            s=max(0,mm.start()-100);print(i,'...',l[s:mm.end()+330].replace('\n',' '));n+=1
            if n>=int(sys.argv[4]) : sys.exit()
