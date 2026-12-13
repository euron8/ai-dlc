import re,sys
f=sys.argv[1]
L=open(f).read().split('\n')
heads=[(i+1,l) for i,l in enumerate(L) if re.match(r'^#{1,4} ',l)]
off=[0]
for l in L: off.append(off[-1]+len(l.encode())+1)
for k,(i,l) in enumerate(heads):
    j=heads[k+1][0] if k+1<len(heads) else len(L)+1
    print(i,j-1,off[j-1]-off[i-1],l[:95])
fences=sum(1 for l in L if l.startswith('```'))
print('lines',len(L),'bytes',off[-1],'fence lines',fences,'minimum-mech',sum(1 for l in L if 'Minimum mechanism' in l))
