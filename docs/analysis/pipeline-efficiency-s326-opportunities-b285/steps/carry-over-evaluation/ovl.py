import subprocess,re,collections
G='/Users/n8/git/graph'
B='_bmad-output/planning-artifacts/s325/'
def sh(*a): return subprocess.run(['git','-C',G]+list(a),capture_output=True,text=True).stdout
def blocks(f):
    t=sh('show','afec3a889:'+f); out=[]; cur=None
    for l in t.split('\n'):
        m=re.match(r'^#{2,4}\s+(F-[\w.\-]+)\s+—\s+(\w+)\s+—\s+(.*)',l)
        m2=re.match(r'^#{2,4}\s+(F-[\w.\-]+)\s+\((\w+)\)\s*(.*)',l)
        if m2:
            cur=[f.split('/')[-1],m2.group(1),m2.group(2).upper(),m2.group(3),[]]; out.append(cur); continue
        if m:
            cur=[f.split('/')[-1],m.group(1),m.group(2),m.group(3),[]]; out.append(cur); continue
        if re.match(r'^#{2,3}\s',l): cur=None
        if cur is not None: cur[4].append(l)
    return out
def toks(b): 
    s=b[3]+' '+' '.join(b[4][:40])
    return set(x for x in re.findall(r'`([^`\n]{6,80})`',s))
def partyblocks():
    out=[]
    for f in sh('ls-tree','-r','--name-only','afec3a889','_bmad-output/party-mode/s325/').split('\n'):
        if re.search(r'carry-over-evaluation-(pm|architect|dev|tea)-',f): out+=blocks(f)
    return out
party=partyblocks()
el=[b for x in list('12345678')+['cross'] for b in blocks(B+'shards/coe-elicitation/%s.md'%x)]
p1=[b for x in list('12345678')+['cross'] for b in blocks(B+'shards/coe-p1/%s.md'%x)]
p2=blocks(B+'coe-adversarial-p2.md')+blocks(B+'coe-adversarial-p3.md')
def overl(tgt,earlier,k=2):
    et=[toks(b) for b in earlier]; res=[]
    for b in tgt:
        t=toks(b); best=max([len(t&e) for e in et]+[0]); res.append((b[0],b[1],b[2],best,len(t)))
    return res
for name,tgt,early in (('elicitation MAJOR vs party',[b for b in el if b[2]=='MAJOR'],party),('pass1 MAJOR vs party+elic',[b for b in p1 if b[2]=='MAJOR'],party+el),('pass2 MAJOR vs party+elic+p1',p2,party+el+p1)):
    r=overl(tgt,early)
    n2=sum(1 for x in r if x[3]>=2); n3=sum(1 for x in r if x[3]>=3)
    print(name,len(r),'share>=2 tokens:',n2,'>=3:',n3,'notokens:',sum(1 for x in r if x[4]==0))
    if 'pass' in name: print([ (x[0][:5],x[1],x[3],x[4]) for x in r])
# severity of party in elicitation minor? control: tokens of a random nonsense
print('control token overlap',max(len(toks(b)&{'zzzqq_nonexistent'}) for b in el))
print('party blocks',len(party),'with tokens',sum(1 for b in party if toks(b)))
f='_bmad-output/party-mode/s325/carry-over-evaluation-tea-1.md'
print([l[:110] for l in sh('show','afec3a889:'+f).split('\n') if l.startswith('#')][:8])
print('--- party seat uniqueness (MAJOR; token share>=2 with any finding of ANOTHER seat file)')
import collections
def seat(b): return re.match(r'carry-over-evaluation-(\w+)-',b[0]).group(1)
res=collections.defaultdict(lambda:[0,0]); cr=[0,0]
tk=[(b,toks(b)) for b in party]
for b,t in tk:
    if b[2]!='MAJOR': continue
    other=[o for ob,o in tk if seat(ob)!=seat(b)]
    uniq= not any(len(t&o)>=2 for o in other)
    k=seat(b); res[k][0]+=1; res[k][1]+=uniq
    if 'cross' in b[0]: cr[0]+=1; cr[1]+=uniq
print({k:'%d unique of %d'%(v[1],v[0]) for k,v in res.items()}, 'cross files: %d unique of %d'%(cr[1],cr[0]))
tot=sum(v[0] for v in res.values()); u=sum(v[1] for v in res.values()); print('all',u,tot)
print('--- downstream: requirements/architecture adversarial MAJOR sharing >=2 tokens with a COE finding (any round)')
coe=party+el+p1+p2
ct=[toks(b) for b in coe]
for f in ['requirements-adversarial-p1.md','requirements-adversarial-p2.md','architecture-adversarial-p1.md']:
    bl=[b for b in blocks(B+f) if b[2] in('MAJOR','CRITICAL')]
    n=0
    for b in bl:
        t=toks(b)
        if any(len(t&c)>=2 for c in ct): n+=1
    print(f,len(bl),'MAJOR/CRIT;',n,'share>=2 tokens with a COE finding')
