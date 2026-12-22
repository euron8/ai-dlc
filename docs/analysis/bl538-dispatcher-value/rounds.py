"""BL-538: wide rounds, dispatched (D) and lead-run (L, bursts of 8+ spawns with gaps of 150 s or less).
Usage: rounds.py OUT  (needs OUT/spawns.json from index_spawns.py; writes OUT/rounds.json, prints one row per round)"""
import json,os,glob,collections,datetime as dt,sys,statistics as st
W=os.path.join(sys.argv[1],'')
R=os.environ.get('EXTRACT_ROOT') or os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
WIN_END=os.environ.get('EXTRACT_WIN_END') or '2099'
D=json.load(open(W+'spawns.json'));meta=D['meta'];par=D['par']
T=lambda s:dt.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
seen=set();calls=[]
for c in sorted((c for c in D['calls'] if c['ts']),key=lambda c:c['ts']):
    if c['id'] in seen:continue
    seen.add(c['id']);calls.append(c)
def span(a):
    f=meta.get(a,{}).get('path')
    if not f or not os.path.exists(f):return None
    lo=hi=None;err=0
    for l in open(f,errors='replace'):
        try:d=json.loads(l)
        except Exception:continue
        t=d.get('timestamp')
        if t and t>WIN_END:continue
        if t: lo=lo or t;hi=t
        if d.get('isApiErrorMessage'):err+=1
    return (T(lo),T(hi),err) if lo else None
spc={}
def sp(a):
    if a not in spc:spc[a]=span(a)
    return spc[a]
lead={}
def L(s):
    if s in lead:return lead[s]
    rows=[];prev=None
    for l in open(R+'/'+s+'.jsonl',errors='replace'):
        try:d=json.loads(l)
        except Exception:continue
        t=d.get('timestamp')
        if not t or t>WIN_END or d.get('isSidechain'):continue
        t=T(t);k=d.get('type')
        if k=='assistant':
            u=d['message'].get('usage') or {}
            ctx=sum(u.get(q) or 0 for q in('input_tokens','cache_creation_input_tokens','cache_read_input_tokens'))
            rows.append((t,'a',d['message'].get('id'),max(0,min(t-(prev or t),900)),ctx,d['message'].get('model')))
        elif k=='system' and d.get('subtype')=='compact_boundary':rows.append((t,'c',None,0,0,''))
        elif k=='user':
            c=d.get('message',{}).get('content');s2=c if isinstance(c,str) else ' '.join(b.get('text','') for b in c if isinstance(b,dict)) if isinstance(c,list) else ''
            rows.append((t,'n' if '<task-notification>' in s2 else 'u',None,0,0,''))
        prev=t
    lead[s]=rows;return rows
def win(s,a,b):
    x=[r for r in L(s) if a<=r[0]<=b]
    ids={r[2] for r in x if r[1]=='a'}
    ctx=[r[4] for r in x if r[1]=='a' and r[4]]
    return dict(turns=len(ids),lmin=sum(r[3] for r in x if r[1]=='a')/60,comp=sum(r[1]=='c' for r in x),notes=sum(r[1]=='n' for r in x),wall=(b-a)/60,ctx=(ctx[0],ctx[-1]) if ctx else (0,0))
nest=collections.defaultdict(list)
for c in calls:
    if c['kind']=='sub':nest[c['owner']].append(c)
rows=[]
lc=[c for c in calls if c['kind']=='lead' and not c['err']]
disp={c['agent'] for c in lc if c['agent'] and (c['rd'] or (c['agent'] in par and meta[c['agent']].get('agentType')=='general-purpose'))}
for c in lc:
    if c['agent'] in disp and sp(c['agent']):
        mem=[x for x in nest[c['agent']] if not x['err']]
        e=max([sp(c['agent'])[1]]+[sp(m['agent'])[1] for m in mem if m['agent'] and sp(m['agent'])])
        last=max([sp(m['agent'])[1] for m in mem if m['agent'] and sp(m['agent'])] or [0])
        r=win(c['owner'],T(c['ts']),e)
        r.update(k='D',n=len(mem),sprint=c['sprint'],desc=c['desc'],s=c['owner'][:8],line=c['line'],redo=0,_a=c['agent'],lag=(sp(c['agent'])[1]-last)/60 if last else None,cap=sum(x['err'] and 'Concurrent' in x['res'] for x in nest[c['agent']]),mdead=sum(1 for m in mem if m['agent'] and sp(m['agent']) and sp(m['agent'])[2]),ts=c['ts']);rows.append(r)

import re
def key(c):
    ty=(c['type'] or '')
    if re.search(r'gate-adj|^dev|general|code-review|ops|protected',ty) and not re.search('party|seat',c['desc'],re.I):return None
    return 'burst'
lastby={}
g=collections.defaultdict(list)
for c in lc:
    if c['agent'] in disp or not c['agent']:continue
    k=key(c)
    if k:g[(c['owner'],k)].append(c)
print('direct keyed members',sum(map(len,g.values())),'of',len(lc),'lead calls; nested with deliv',sum(1 for c in calls if c['kind']=='sub' and c.get('deliv')))
rel=lambda p:re.sub(r'^/.*?/(?=_bmad-output/|docs/)','',p)   # one deliverable, absolute or repo-relative
bypath=collections.defaultdict(list)
for c in calls:
    if not c['err'] and c.get('deliv'):bypath[rel(c['deliv'])].append(c)
def redo(mem,a,b):
    n=0
    for m in mem:
        if m.get('deliv') and any(T(m['ts'])<T(x['ts'])<=T(m['ts'])+86400 and x['id']!=m['id'] for x in bypath[rel(m['deliv'])]):n+=1
    return n
for r in rows:pass
for (o,t),cs in g.items():
    cur=[]
    def flush():
        S=[sp(m['agent']) for m in cur if sp(m['agent'])]
        if len(cur)<8 or not S:return
        a=T(cur[0]['ts']);b=max(x[1] for x in S);r=win(o,a,b)
        er=sum(1 for c in calls if c['kind']=='lead' and c['owner']==o and c['err'] and 'Concurrent' in c['res'] and a<=T(c['ts'])<=b)
        r.update(k='L',n=len(cur),sprint=cur[0]['sprint'],desc=(cur[0]['type'] or '')+': '+cur[0]['desc'][:44],s=o[:8],line=cur[0]['line'],lag=None,cap=er,mdead=sum(1 for x in S if x[2]),ts=cur[0]['ts'],redo=redo(cur,a,b));rows.append(r)
    for c in cs:
        if cur and T(c['ts'])-T(cur[-1]['ts'])>150: flush();cur=[]
        cur.append(c)
    flush()
rows.sort(key=lambda r:r['ts'])

for r in rows:
    if r['k']=='D':r['redo']=redo([x for x in nest[r['_a']] if not x['err']],0,0)
json.dump(rows,open(W+'rounds.json','w'))
for r in rows:
    if r['k']=='D' or r['n']>=12: print('redo',r['redo'],r['k'],r['sprint'],r['ts'][5:16],r['s'],'n%d'%r['n'],'turns %d'%r['turns'],'t/m %.2f'%(r['turns']/r['n'] if r['n'] else 0),'lmin %.1f'%r['lmin'],'wall %.0f'%r['wall'],'comp',r['comp'],'cap',r['cap'],'dead',r['mdead'],'ctx %dk>%dk'%(r['ctx'][0]/1e3,r['ctx'][1]/1e3),'lag','-' if r['lag'] is None else '%.1f'%r['lag'],'|',r['desc'][:42])
print('SUMMARY s322+')
for lo,hi in((8,14),(15,24),(25,49),(50,200)):
    for k in 'DL':
        x=[r for r in rows if r['k']==k and lo<=r['n']<=hi and r['sprint']>=322]
        if x:
            m=lambda q:st.median(r[q] for r in x);N=sum(r['n'] for r in x)
            print(lo,hi,k,'rounds',len(x),'members',N,'med turns %.0f lmin %.1f wall %.0f'%(m('turns'),m('lmin'),m('wall')),'turns/member %.2f lmin/member %.2f'%(sum(r['turns'] for r in x)/N,sum(r['lmin'] for r in x)/N),'compactions',sum(r['comp'] for r in x),'rounds with',sum(r['comp']>0 for r in x),'redo',sum(r['redo'] for r in x),'dead',sum(r['mdead'] for r in x),'cap refusals',sum(r['cap'] for r in x),'notif/member %.2f'%(sum(r['notes'] for r in x)/N))
