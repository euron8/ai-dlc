import json,glob,os,datetime as dt
R=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
T=lambda s:dt.datetime.fromisoformat(s.replace('Z','+00:00'))
rows=[];nf=0
for f in glob.glob(R+'/*.jsonl'):
    if os.path.getmtime(f)<dt.datetime(2026,12,13).timestamp(): continue
    nf+=1; use={}
    for l in open(f,errors='replace'):
        try:r=json.loads(l)
        except: continue
        ts=r.get('timestamp'); m=r.get('message') or {}
        if not ts or not ('2026-12-13T07:00'<ts<'2026-12-23T06:00'): continue
        c=m.get('content')
        if r.get('type')=='assistant' and isinstance(c,list):
            for x in c:
                if x.get('type')=='tool_use' and x.get('name')=='AskUserQuestion': use[x['id']]=(ts,x['input'])
        elif r.get('type')=='user':
            if isinstance(c,list):
                for x in c:
                    if x.get('type')=='tool_result' and x.get('tool_use_id') in use:
                        a,inp=use.pop(x['tool_use_id'])
                        t=x.get('content'); t=t if isinstance(t,str) else ' '.join(y.get('text','') for y in t if isinstance(y,dict))
                        rows.append((a,ts,os.path.basename(f)[:8],bool(x.get('is_error')),' || '.join(q.get('header','')+': '+q.get('question','')[:260] for q in inp.get('questions',[])),' ## '.join(__import__('re').findall(r'="([^"]{0,80})"',t))))
            elif isinstance(c,str) and not r.get('isMeta') and not r.get('isSidechain') and not c.startswith('<') and not r.get('isCompactSummary'):
                rows.append((ts,ts,os.path.basename(f)[:8],False,'HUMAN',c[:260]))
    for a,(ts,inp) in use.items(): rows.append((ts,ts,os.path.basename(f)[:8],True,'UNANSWERED '+inp['questions'][0].get('question','')[:200],''))
print('files',nf,'rows',len(rows))
for a,b,s,e,q,ans in sorted(set(rows)):
    print(a[5:16],b[11:16],round((T(b)-T(a)).total_seconds()/60,1),s,'ERR' if e else '',q.replace('\n',' '),'=>',ans.replace('\n',' '))
