import re,sys
t=open('/Users/n8/git/ai-dlc-285-efficiency/CHANGELOG.md').read()
parts=re.split(r'(?m)^## \[(0\.\d+\.\d+)\][^\n]*\n',t)
d={parts[i]:parts[i+1] for i in range(1,len(parts),2)}
for n in sys.argv[1:]:
    b=d['0.%s.0'%n]
    print('==',n)
    for ln in b.split('\n'):
        if ln.startswith('- ') or ln.startswith('###'):
            print('  ',ln[:330])
