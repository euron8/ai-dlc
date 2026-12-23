import re,collections,sys
from pop import *
exec(open(D+'/q3.py').read().split('ev_all = []')[0].split('from pop import *')[1])
src=open(D+'/q12.py').read()
exec(src[src.index('Q = r"""'):src.index('terms = {')].split('lit = collections.Counter()')[0])
from mj2 import status
def atoms(s):
    s=s[1:-1] if s[:1] in "'\"" else s
    out=set()
    for a in re.split(r'\\\||\|',s):
        a=a.strip('()'); a=re.sub(r'\[0-9\](\+|\*|\\\{[\d,]+\\\})?','N',a); a=re.sub(r'\d+','N',a)
        a=a.lstrip('^').strip()
        if len(a)>=2 and a not in ('==','--'): out.add(a[:40])
    return out
def patterns(c):
    return [s for t,s in pats(c) if not (t=='sed' and not s.lstrip("'\"").startswith('/'))]
FIELD={'finding heading/id (###, F-n)':r'###|\bF-','severity / CRITICAL MAJOR MINOR':r'CRITICAL|MAJOR|MINOR|severity|findings_(critical|major|minor)',
 'counts / blocking':r'findings_|blocking|count','verdict':r'[Vv]erdict|VERDICT|DIVERGENT|EXIT_','disposition / escalated':r'disposition|ESCALAT|escalat',
 'closes':r'closes','source:':r'source','shard: / Shard headings':r'[Ss]hard','edit:':r'edit:','completion marker':r'seat-complete|repair-complete|-complete',
 'artifact sha / bytes':r'artifact_sha|sha_before|sha_after|\bsha\b|shasum|bytes|seal','resolves_divergence':r'resolves_divergence|resolution','quote/evidence':r'[Qq]uote|[Ee]vidence',
 'repair_introduced/underived/derived':r'repair_introduced|underived|derived','headings ^## / ^#':r'(^|\||\^)##?(?!#)','operator/decision':r'operator|DECI|[Dd]ecision'}
def briefonly(c):
    toks=[t for t in re.findall(r"[\w$\{\}./*?\[\]-]+",c) if 's3' in t or re.search(r'\.(md|txt|brief|tsv)$',t) or 'rounds/' in t or 'shards/' in t]
    return bool(toks) and all(re.search(r'rounds|\.brief|focus|dispatcher',t) for t in toks if '/' in t or '.' in t)
R=[p for p in POP if p[4]=='rec']
def q2(P,label):
    at=collections.Counter(); fl=collections.Counter(); n=0
    for p in P:
        ps=patterns(cmd(p[3]))
        if not ps: continue
        n+=1
        for a in set().union(*[atoms(s) for s in ps]): at[a]+=1
        for k,rx in FIELD.items():
            if any(re.search(rx,s.strip("'\"")) for s in ps): fl[k]+=1
    print('== Q2',label,'calls with a search pattern',n); print('atoms',at.most_common(14)); print('fields',fl.most_common())
B=[p for p in R if p[3]['n']=='Bash']
q2(B,'all Bash'); nb=[p for p in B if not briefonly(cmd(p[3]))]; q2(nb,'excluding brief-only')
print('record reads: brief/focus-only',sum(briefonly(cmd(p[3])) for p in R),'of',len(R))
# all tool_use unit
al=collections.Counter()
for s,(ev,res) in ses.items():
    for k,t,x in ev:
        if k=='tu' and not denied(res,x['id']) and kind(x['n'],x['a'])=='b' and sub(x['a']): al[sub(x['a'])]+=1
print('all executed tool_use (not first-only)',al)
# Q4 split
L=[p for p in POP if p[4]=='list']
sp=collections.Counter(); t2=collections.Counter()
for p in L:
    c=cmd(p[3]); 
    reads=bool(re.search(r"(^|[;&|\n(]\s*|\bdo\s+)(grep|rg|sed|awk|cat|head|tail|python3)\b",c)) or p[3]['n']=='Read'
    # head/tail after a pipe only trim output
    reads=p[3]['n']!='Bash' or any(re.match(r"\s*(?:\w+=\S+\s+)*(?:do\s+|then\s+)?(grep|rg|sed|awk|cat|head|tail|python3)\b",g) for g in re.split(r"\n|;|&&|\|\||\$\(",c))
    if not reads: k='pure listing (ls/find/wc/stat)'
    elif re.search(r'shards/[^\s;|]*?(\.md|\*)',c) and not re.search(r'\.brief',c): k='shard content read'
    elif re.search(r'\.brief|dispatcher',c) and not re.search(r'shards/[^\s;|]*\.md',c): k='brief content read'
    elif re.search(r'shards/[^\s;|]*?(\.md|\*)',c): k='shard + brief in one'
    elif re.search(r'map|partition|join-plan|\.tsv|manifest',c): k='map/partition/plan file'
    else: k='other content read'
    sp[k]+=1
print('== Q4 split',len(L),sp.most_common())
# Q3 on confirmed events
def what(y):
    c=cmd(y)
    if y['n'] in ('ToolSearch',) or 'advisor' in y['n'] or 'ctx_search' in y['n']: return None
    if re.search(r'adversarial-p|repair-p|resolution-p|shards/|-party-|elicitation|findings-',c) and not re.search(r'scripts/ai-dlc',c): return 'record'
    if re.search(r'scripts/ai-dlc',c): return 'engine script'
    if re.search(r'\.claude/(skills|rules)',c): return 'step/rule prose'
    return 'other'
for nm,lab in (('merge-adversarial-shards','merge'),('join-remediator-shards','join')):
    E=sorted((t,s,i) for s,(ev,res) in ses.items() for i,(k,t,x) in enumerate(ev) if k=='tu' and x['n']=='Bash' and not denied(res,x['id']) and inv(x['a'].get('command',''),nm) and status(lab,nm,x,res[x['id']][0])=='ok')
    nxt=collections.Counter(); mix=collections.Counter(); fl=collections.Counter(); per=[]; chains=[]
    for t,s,i in E:
        ev,res=ses[s]; rr=[]; a='end'
        for k,t2_,y in ev[i+1:]:
            if k!='tu' or denied(res,y['id']): continue
            z=act(y)
            if z is None:
                w=what(y)
                if w: mix[w]+=1
                if w=='record': rr.append(y)
                continue
            if z=='wait' or z.startswith('script:') or z==lab: continue
            a=z; break
        nxt[re.sub(r':.*','',a)]+=1; per.append(len(rr)); chains.append((t,s,i,rr,a))
        ps=[q for r in rr if r['n']=='Bash' for q in patterns(cmd(r))]
        for k,rx in FIELD.items():
            if any(re.search(rx,q.strip("'\"")) for q in ps): fl[k]+=1
    per2=sorted(per)
    print('== Q3',lab,'confirmed events',len(E),'next',nxt.most_common()); print('reads by class',mix.most_common(),'record reads total',sum(per),'median',per2[len(per2)//2],'events with 0',per.count(0))
    print('events whose record-read patterns name a field',fl.most_common())
    cand=[c for c in chains if c[3]]
    for j in (len(cand)//8,len(cand)//2,len(cand)*7//8):
        t,s,i,rr,a=cand[j]
        print('--',t[:16],s,'records',len(rr),'NEXT',a)
        for r in rr[:5]:
            if r['n']=='Read': print('    Read',re.sub(r'.*/s327/','',cmd(r)),r['a'].get('offset'),r['a'].get('limit'))
            else: print('    pat',[q[:70] for q in patterns(cmd(r))][:4],'files',sorted({re.sub(r'.*/','',w) for w in re.findall(r'[\w$./-]+\.md',cmd(r))})[:4], 'sedrange' if re.search(r"sed -n '?\d+,\d+p",cmd(r)) else '')
