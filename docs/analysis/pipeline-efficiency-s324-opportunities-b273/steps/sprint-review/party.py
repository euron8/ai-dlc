import subprocess,re,collections,sys
R='53f4d670b';A='_bmad-output/implementation-artifacts/s324'
def show(p): return subprocess.run(['git','-C','/Users/n8/git/graph','show',f'{R}:{p}'],capture_output=True,text=True).stdout
f=show(A+'/sprint-review-party-findings.md')
rows=[]
for l in f.splitlines():
    m=re.match(r'\| sprint-review-([a-z]+)-(\w+)\.md \| (F-\d+) \| (\w+) \|',l)
    if m: rows.append(m.groups())
print('findings parsed',len(rows))
sev=collections.defaultdict(collections.Counter)
for role,n,fid,s in rows: sev[role][s]+=1
for r,c in sorted(sev.items()): print(r,sum(c.values()),dict(c))
cross=collections.Counter((r,s) for r,n,f_,s in rows if n=='cross')
print('cross',cross)
d=show(A+'/sprint-review-party-disposition.md')
disp={}
for l in d.splitlines():
    m=re.match(r'\| ([a-z]+-\w+) \| (F-\d+) \| (\w+) \| (\w+) \|',l)
    if m: disp[(m.group(1),m.group(2))]=(m.group(3),m.group(4))
print('disp rows',len(disp))
dc=collections.Counter(v[1] for v in disp.values()); print(dc)
# major by role & disposition
for (k,f_),(s,dd) in sorted(disp.items()):
    if s in('major','important','medium'): pass
print(collections.Counter((k.split('-')[0],s) for (k,f_),(s,dd) in disp.items() if s=='major'))
