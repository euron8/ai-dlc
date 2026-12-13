import sys,collections,re
f=sys.argv[1]
c=collections.Counter(); sub=collections.Counter()
for l in open(f):
    p=l.rstrip("\n").split("\t")
    if len(p)<7: continue
    c[p[3]]+=1
    m=re.search(r'deploy-validate-run\.sh\s+([a-z-]+)',p[5])
    if m and p[3]=='Bash': sub[m.group(1)]+=1
print(c.most_common(15)); print(dict(sub))
