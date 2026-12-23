import subprocess,re,json,glob,os,collections,datetime as dt
G='/Users/n8/git/graph';B='ai-dlc/carry-over/epic-fvs-closeout';P='_bmad-output/planning-artifacts/s327/'
D='/private/tmp/claude-501/s/993211726063/scratchpad/stories-ts.AM2Pmz/'
def g(*a): return subprocess.run(['git','-C',G,*a],capture_output=True,text=True).stdout
def stories(sha): return {f.split('/')[-1]:g('show',sha+':'+f) for f in g('ls-tree','--name-only',sha,P+'stories/').split()}
a,b=stories('13fd307ae'),stories('92586c314')
A='\n'.join(a.values());Bt='\n'.join(b.values())
print('== p4 quote check')
t=open(D+'p4.md').read()
blocks=re.split(r'(?m)^(?=#{2,4} )',t)
n=0
for k in blocks:
    h=k.split('\n')[0]
    if not re.search(r'\bMAJOR\b',h): continue
    qs=re.findall(r'(?m)^[\s\-*]*quote:\s*(.*)$',k)
    res=[]
    for q in qs:
        s=q.split(': ',1)[1] if re.match(r'[\w.-]+: ',q) else q
        res.append((s[:50],'inP3in=%d'%(s in A),'inP4in=%d'%(s in Bt)))
    n+=1;print(h[:90],res)
print('major blocks',n)
print('== fbe30b8b7'); print(' '.join(l for l in g('log','-1','--format=%B','fbe30b8b7').split('\n') if re.search(r'(?i)unjoin|block|underived|snapshot',l))[:700])
for l in open(D+'p3.md').read().split('\n'):
    if re.search(r'(?i)unjoined|NOTE.*(snapshot|quote)',l): print('p3:',l[:220]);
print('== CRITICAL heads')
for p in (5,6,7):
    for k in re.split(r'(?m)^(?=#{2,4} )',open(D+'p%d.md'%p).read()):
        h=k.split('\n')[0]
        if re.search(r'\bCRITICAL\b',h): print('p%d'%p,h[:200],'||',' '.join(k.split('\n')[1:6])[:350])
print('== changed ACs -> strategy rows')
def acs(x): return {m.group(1):l for l in x.split('\n') for m in [re.match(r'\s*- \*\*(AC[0-9]+[a-z]?)\b',l)] if m}
old,new=stories('1c4c1d743'),stories(B)
ts=g('show',B+':'+P+'test-strategy.md')
ids=re.findall(r'(?m)^\| *(ST327-[^ |]+) *\|',ts)
print('sample ids',ids[:4])
ch=[]
for f in old:
    s=re.match(r'story-(\d+)-(\d+)',f); sid='%s.%s'%s.groups()
    x,y=acs(old[f]),acs(new[f])
    ch+=[(sid,k) for k in x if x[k]!=y.get(k)]
hit=[i for i in ids if any(re.match(r'ST327-%s-%s(\D|$)'%(re.escape(s),k),i) for s,k in ch)]
print('changed ACs',len(ch),'rows',len(hit),'of',len(ids))
print('== lead reads of test-strategy after 01:20Z 12-16')
c=collections.Counter()
for f in glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/*.jsonl')):
    for l in open(f):
        if 'test-strategy.md' not in l or '"tool_use"' not in l: continue
        d=json.loads(l)
        if not('2026-12-16T01:20'<d.get('timestamp','')<'2026-12-23T06'): continue
        for x in (d.get('message') or {}).get('content',[]):
            if isinstance(x,dict) and x.get('type')=='tool_use' and 's327/test-strategy.md' in json.dumps(x['input']): c[x['name']]+=1
print(dict(c))
print('== p5 wall')
sp=[json.loads(l) for l in open('/private/tmp/claude-501/s/993211726063/scratchpad/out/spawns.jsonl')]
p5=[a for a in sp if a['sprint']==327 and '12-20T23:00'<=a['start'][5:16]<'12-20T23:40' and a['role']=='adversary']
for a in sorted(p5,key=lambda a:a['end'])[-3:]: print(a['description'],a['end'][5:19],round(a['minutes']))
print(len(p5),sum(a['minutes'] for a in p5))
