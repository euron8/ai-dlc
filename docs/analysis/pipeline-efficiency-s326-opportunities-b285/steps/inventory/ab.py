import re
t=open('/Users/n8/git/ai-dlc-285-efficiency/CHANGELOG.md').read()
parts=re.split(r'(?m)^## \[(0\.\d+\.\d+)\][^\n]*\n',t)
d={parts[i]:parts[i+1] for i in range(1,len(parts),2)}
rng=' '.join(d['0.%d.0'%n] for n in range(1282,1343))
for name,p in [('CONTROL layer-entry audit','layer-entry audit'),('extension required steps','required steps|steps? the extension|extension.{0,40}(adds|requires).{0,30}step'),('decision shape','decision shape|shape check'),('read-only checks one block','one block|single block'),('standing ruling proposed on repeat','repeats? a decision|repeated decision'),('adversarial path overwrite','bug-analysis-adversarial'),('last action handoff check','last action'),('Skill list roles','skills list'),('step files reduced','step file.{0,30}(smaller|reduced|shrunk)'),('role contract embedded','embedded role|role contract')]:
    ms=re.findall('.{0,80}(?:%s).{0,80}'%p,rng,flags=re.I)
    print(name,len(ms)); [print('    ',m.replace('\n',' ')[:200]) for m in ms[:2]]
