import re,sys
t=open('/Users/n8/git/ai-dlc-285-efficiency/CHANGELOG.md').read()
parts=re.split(r'(?m)^## \[(0\.\d+\.\d+)\][^\n]*\n',t)
d={}
for i in range(1,len(parts),2): d[parts[i]]=parts[i+1]
for n in range(1282,1343):
    v='0.%d.0'%n
    b=d.get(v,'')
    ids=sorted(set(re.findall(r'BL-\d+',b)),key=lambda x:int(x[3:]))
    txt=' '.join(b.split())[:520]
    print('%d len=%d ids=%s\n   %s'%(n,len(b),','.join(ids[:14]),txt))
