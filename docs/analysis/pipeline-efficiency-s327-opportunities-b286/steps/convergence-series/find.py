import re,sys
d='/Users/n8/git/graph/_bmad-output/planning-artifacts/s327/'
W=int(sys.argv[1]); sev=sys.argv[2].split(','); body=int(sys.argv[3])
for n in sys.argv[4:]:
    t=open(d+n+'.md').read()
    ri=re.findall(r'^repair_introduced_keys:\s*(.*)$',t,re.M)
    shard=None; cnt=0
    print('=====',n,'RI=',ri[-1] if ri else '-')
    L=t.splitlines()
    for i,l in enumerate(L):
        m=re.match(r'^## Shard: (.*)',l)
        if m: shard=m.group(1)
        m=re.match(r'^#{2,4} +(?:\[?)((?:[\w.]+[ -])?F-?\d+\w*)\]? *[—:-]+ *\*{0,2}(CRITICAL|MAJOR)\b\*{0,2}(.*)',l)
        if m and m.group(2) in sev:
            cnt+=1
            print(f'[{shard}] {m.group(1)} {m.group(2)} {m.group(3)[:W]}')
            if body:
                j=i+1; out=''
                while j<len(L) and not L[j].startswith('#') and len(out)<body: out+=L[j]+' '; j+=1
                print('     ',out[:body])
    print('count',cnt)
