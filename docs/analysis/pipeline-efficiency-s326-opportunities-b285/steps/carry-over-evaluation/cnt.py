import subprocess,re,collections,sys
G='/Users/n8/git/graph'
def sh(*a): return subprocess.run(['git','-C',G]+list(a),capture_output=True,text=True).stdout
def files(prefix,pat):
    return [f for f in sh('ls-tree','-r','--name-only','afec3a889',prefix).split('\n') if f and re.search(pat,f)]
def count(fl):
    c=collections.Counter(); per={}
    for f in fl:
        t=sh('show','afec3a889:'+f)
        cc=collections.Counter()
        for l in t.split('\n'):
            m=re.match(r'^#{2,4}\s+(?:Finding\s+)?(F-[\w.\-]+)\b.*?\b(CRITICAL|MAJOR|MINOR|Critical|Major|Minor|critical|major|minor)\b',l)
            if m: cc[m.group(2).upper()]+=1
        per[f.split('/')[-1]]=dict(cc); c.update(cc)
    return c,per
B='_bmad-output/planning-artifacts/s325/'
for name,fl in [('party',files('_bmad-output/party-mode/s325/','carry-over-evaluation-(pm|architect|dev|tea)-')),
                ('elicitation',files(B+'shards/coe-elicitation/',r'\.md$')),
                ('pass1',files(B+'shards/coe-p1/',r'\.md$')),
                ('pass2',[B+'coe-adversarial-p2.md']),('pass3',[B+'coe-adversarial-p3.md'])]:
    c,per=count(fl); print(name,len(fl),dict(c)); 
    if name!='party': print('  ',per)
c,per=count(files('_bmad-output/party-mode/s325/','carry-over-evaluation-(pm|architect|dev|tea)-'))
agg=collections.defaultdict(collections.Counter)
for k,v in per.items():
    seat=re.match(r'carry-over-evaluation-(\w+)-',k).group(1); agg[seat].update(v)
print({s:dict(v) for s,v in agg.items()})
print('cross',{k:v for k,v in per.items() if 'cross' in k})
