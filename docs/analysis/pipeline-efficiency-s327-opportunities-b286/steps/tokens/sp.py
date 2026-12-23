"""sp.py: declared span (brief 'lines a-b') vs Read offset/limit of the subject; sibling-brief identical bytes. python3 -I sp.py"""
import collections, re, json, os, glob
exec(open('/private/tmp/claude-501/s/993211726063/scratchpad/tokens-subagent.W32KnP/sj.py').read().split('for a in (sys.argv[1:]')[0])
G='/Users/n8/git/graph/'
def briefpath(r):
    for t in r['tools']:
        if t[0]=='Read' and t[5] is False and t[1].endswith('.brief'): return t[1]
    return None
g=collections.defaultdict(lambda:[0,0,0,0,0.0,0.0,0])
nb=collections.Counter(); ex=[]
for r in S(327):
    p=briefpath(r)
    if not p or not os.path.exists(p): continue
    txt=open(p,errors='replace').read(); nb[r['seat']]+=1
    spans=[(int(a),int(b)) for a,b in re.findall(r'(?:Your span|span|part)[^\n]{0,30}?lines (\d+)\s*[-–]\s*(\d+)',txt,re.I)]
    if not spans: continue
    m=re.search(r'docs/architecture\.md|planning-artifacts/prd\.md|SPEC\.md',txt)
    if len(ex)<4: ex.append((r['seat'],r['step'],spans[:3],m.group(0) if m else None))
    k=(r['seat'],r['step']); v=g[k]; v[0]+=1
    for t in r['tools']:
        if t[0]!='Read' or t[5] is not False: continue
        c=cls(t[1])
        if c not in ('architecture','PRD','SPEC'): continue
        off=t[2] or 1; lim=t[3] or 2000; lo,hi=off,off+lim-1
        inside=sum(max(0,min(hi,b)-max(lo,a)+1) for a,b in spans)
        fr=min(1,inside/(hi-lo+1)); w,cc=carried(r,t)
        v[1]+=t[4]*fr; v[2]+=t[4]*(1-fr); v[4]+=(w+cc)*fr; v[5]+=(w+cc)*(1-fr)
print('briefs found',dict(nb)); print(ex)
print('seat,step: n spawns with declared span; subject KB inside, outside; $ inside, outside')
for k,v in g.items(): print(k,v[0],round(v[1]/1e3),round(v[2]/1e3),round(v[4],1),round(v[5],1))
print('--- sibling brief identity per round (bytes of lines present in ALL sibling briefs / median brief bytes)')
rounds=sorted(glob.glob(G+'_bmad-output/planning-artifacts/s327/rounds/*/'))
tot=[0,0]
for d in rounds:
    fs=[f for f in glob.glob(d+'*.brief') if 'cross' not in f]
    if len(fs)<3: continue
    L=[open(f,errors='replace').read().split('\n') for f in fs]
    common=set(L[0]).intersection(*map(set,L[1:]))
    sz=[sum(len(x.encode())+1 for x in l) for l in L]; cm=sum(sum(len(x.encode())+1 for x in l if x in common) for l in L)
    tot[0]+=cm; tot[1]+=sum(sz)
    if re.search(r'stories-p1/|requirements-p4/|architecture-party/|requirements-p1/',d): print(d.split('rounds/')[1],len(fs),round(med(sz)/1e3,1),'KB common frac',round(cm/sum(sz),2))
print('all rounds common fraction',round(tot[0]/tot[1],2),'total KB',round(tot[1]/1e3))
# brief reads carried, by seat
b=collections.Counter(); n=collections.Counter()
for r in S(327):
    for t in r['tools']:
        if t[0]=='Read' and t[5] is False and t[1].endswith('.brief'):
            w,c=carried(r,t); b[r['seat']]+=w+c; n[r['seat']]+=t[4]
print('brief-read $ by seat',{k:(round(v,1),round(n[k]/1e3)) for k,v in b.most_common()}, round(sum(b.values()),1))
# own role file reads in s327 where contract embedded
c=collections.Counter(); d=collections.Counter()
for r in S(327):
    for t in r['tools']:
        if t[0]=='Read' and t[5] is False and re.search(r'team-roles/'+re.escape(r['role'])+r'\.md',t[1]):
            w,cc=carried(r,t); c[(r['role'],r['seat'],r['step'])]+=w+cc; d[(r['role'],r['seat'],r['step'])]+=1
print('own-role reads', [(k,d[k],round(v,1)) for k,v in c.most_common(10)])
s=collections.Counter()
for r in S(327):
    if any(t[0]=='Read' and t[5] is False and re.search(r'team-roles/'+re.escape(r['role'])+r'\.md',t[1]) for t in r['tools']):
        txt=r['brief']+(open(briefpath(r),errors='replace').read() if briefpath(r) and os.path.exists(briefpath(r)) else '')
        m=re.search(r'[^\n.]{0,80}(?:read|Read)[^\n]{0,60}(?:role contract|team-roles)[^\n]{0,80}',txt); s[(m.group(0)[:150] if m else 'NO INSTRUCTION IN PROMPT/BRIEF')]+=1
for k,v in s.most_common(6): print(v,k)
