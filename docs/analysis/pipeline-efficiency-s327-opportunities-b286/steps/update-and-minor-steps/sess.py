import json,glob,os,re,datetime,collections
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
LO='2026-12-12T19:47';HI='2026-12-23T06:00'
out=[]
for f in glob.glob(P+'*.jsonl'):
    if os.path.getmtime(f) < 1796000000-10**7: pass
    n=collections.Counter(); first=last=None; ev=[]
    for line in open(f,errors='replace'):
        try: r=json.loads(line)
        except: continue
        t=r.get('timestamp')
        if not t or t<LO or t>HI: continue
        first=first or t; last=t
        m=r.get('message') or {}
        c=m.get('content')
        if r.get('type')=='user' and not r.get('isMeta'):
            tx=c if isinstance(c,str) else ' '.join(x.get('text','') for x in c if isinstance(x,dict) and x.get('type')=='text') if isinstance(c,list) else ''
            if tx.strip() and not (isinstance(c,list) and any(isinstance(x,dict) and x.get('type')=='tool_result' for x in c)):
                ev.append((t,'H',tx[:150].replace('\n',' ')))
        if isinstance(c,list):
            for x in c:
                if isinstance(x,dict) and x.get('type')=='tool_use':
                    n[x['name']]+=1
                    i=x.get('input') or {}
                    s=json.dumps(i)
                    if x['name']=='Skill': ev.append((t,'S',s[:100]))
                    elif x['name']=='Bash' and re.search(r'pull\.sh|reconcile/|ai-dlc-update|readopt|push-candidate',i.get('command','')):
                        ev.append((t,'B',i.get('command','')[:160].replace('\n',' ')))
                    elif x['name']=='AskUserQuestion': ev.append((t,'ASK',s[:100]))
    if first:
        k=sum(1 for e in ev if e[1]=='B' and 'pull.sh' in e[2])
        out.append((first,last,os.path.basename(f)[:8],sum(n.values()),k,ev))
out.sort()
D=os.path.dirname(os.path.abspath(__file__))
with open(D+'/events.txt','w') as w:
    for a,b,s,n,k,ev in out:
        w.write(f'== {s} {a[5:19]} {b[5:19]} calls={n} pullsh={k}\n')
        for e in ev: w.write(f'{e[0][5:19]} {e[1]} {e[2]}\n')
for a,b,s,n,k,ev in out:
    sk=[e[2] for e in ev if e[1]=='S']
    h=[e[2][:60] for e in ev if e[1]=='H'][:3]
    print(s,a[5:16],b[5:16],n,k,'upd' if any('ai-dlc-update' in x for x in sk) or any('ai-dlc-update' in x for x in h) else '', sum(1 for e in ev if e[1]=='B'), h[:2])
