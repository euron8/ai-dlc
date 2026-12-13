import re
L=open('/Users/n8/git/ai-dlc-285-efficiency/core/skills/ai-dlc/steps/stories-test-strategy.md').read().split('\n')
H=[(i+1,l) for i,l in enumerate(L) if re.match(r'^##+ ',l)]
H.append((len(L)+1,'END'))
tot=sum(len(l.encode())+1 for l in L)
print('total bytes',tot,'lines',len(L),'fences',sum(1 for l in L if l.startswith('```')))
for (a,t),(b,_) in zip(H,H[1:]):
    by=sum(len(l.encode())+1 for l in L[a-1:b-1])
    print('%4d-%4d %6d B %4.1f%%  %s'%(a,b-1,by,100*by/tot,t[:60]))
