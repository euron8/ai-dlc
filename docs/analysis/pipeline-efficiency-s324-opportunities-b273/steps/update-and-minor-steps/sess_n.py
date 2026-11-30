import json,re,sys,os,collections
S='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
OUT=os.path.dirname(os.path.abspath(__file__))
U=[json.loads(l) for l in open(S+'units.jsonl')]
G=[json.loads(l) for l in open(S+'segs.jsonl')]
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
rx_br=re.compile(r'ai-dlc-update/(\d+\.\d+\.\d+)-(reconcile|self-update)')
rx_pull=re.compile(r'reconcile/pull\.sh\s+(\w[\w-]*)')
res=[]
for u in U:
    if u['kind']!='lead' or u['sprint']!=int(os.environ['SPR']): continue
    f=P+u['unit']+'.jsonl'
    if not os.path.exists(f): continue
    tu={}   # id -> (name, input, ts)
    ev=[]
    rs={}
    for l in open(f):
        try: d=json.loads(l)
        except: continue
        ts=d.get('timestamp')
        m=d.get('message')
        if not isinstance(m,dict): continue
        c=m.get('content')
        if not isinstance(c,list): continue
        for b in c:
            if not isinstance(b,dict): continue
            if b.get('type')=='tool_use': tu[b['id']]=(b['name'],b.get('input',{}),ts)
            elif b.get('type')=='tool_result':
                rs[b['tool_use_id']]=(ts,bool(b.get('is_error')),b.get('content'))
    r=dict(unit=u['unit'],first=u['first'],last=u['last'],comp=u['compactions'],humans=u['humans'],
           skills=u.get('skills',{}),vers=collections.Counter(),pull=collections.Counter(),asks=0,askwait=0.0,
           spawns=0,push=0,prcreate=0,prmerge=0,calls=0,askhdr=[])
    for i,(n,inp,ts) in tu.items():
        if i not in rs: continue
        rts,err,cont=rs[i]
        if err: continue
        r['calls']+=1
        if n=='Bash':
            cmd=inp.get('command','')
            for v,k in rx_br.findall(cmd): r['vers'][v+'-'+k]+=1
            for s in rx_pull.findall(cmd): r['pull'][s]+=1
            if re.search(r'git push|self-update-push|push-drain',cmd): r['push']+=1
            if 'gh pr create' in cmd: r['prcreate']+=1
            if 'gh pr merge' in cmd: r['prmerge']+=1
        elif n=='AskUserQuestion':
            r['asks']+=1
            from datetime import datetime
            def p(x): return datetime.fromisoformat(x.replace('Z','+00:00'))
            r["askwait"]+=((p(rts)-p(ts)).total_seconds() if rts and ts else 0)
            qs=inp.get('questions',[])
            r['askhdr']+=[q.get('header','')+': '+q.get('question','')[:90] for q in qs]
        elif n in('Agent','Task'): r['spawns']+=1
    segs=[g for g in G if g['unit']==u['unit']]
    r['active']=sum(g['active'] for g in segs)/60
    r['opwait']=sum(g['op_wait'] for g in segs)/60
    r['agentwait']=sum(g['agent_wait'] for g in segs)/60
    r['steps']={g['step']:round(g['active']/60,1) for g in segs}
    r['modelcalls']=sum(v[4] for v in u['tok'].values())
    res.append(r)
for r in res:
    r['vers']=dict(r['vers']); r['pull']=dict(r['pull'])
json.dump(res,open(OUT+'/sess'+os.environ['SPR']+'.json','w'),default=str,indent=0)
for r in sorted(res,key=lambda r:r['first']):
    print(r['unit'][:8],r['first'][5:16],r['last'][5:16],'act%.0f'%r['active'],'calls',r['calls'],'mc',r['modelcalls'],'cmp',r['comp'],'asks',r['asks'],'aw%.0f'%(r['askwait']/60),'sp',r['spawns'],'push',r['push'],'pr',r['prcreate'],r['prmerge'],'pull',r['pull'],list(r['vers']),{k:v for k,v in r['steps'].items() if k!='pre-step'})
