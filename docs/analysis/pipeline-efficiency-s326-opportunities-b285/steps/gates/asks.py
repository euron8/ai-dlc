import json,glob,sys,datetime as dt
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
T=lambda s: dt.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
a,b=T(sys.argv[1]),T(sys.argv[2])
us=[json.loads(l) for l in open(O+'units.jsonl')]
for u in us:
    if u['kind']!='lead' or not (T(u['last'])>a and T(u['first'])<b): continue
    f=glob.glob('/Users/n8/.claude/projects/-Users-n8-git-graph/'+u['unit']+'.jsonl')
    if not f: print('nofile',u['unit']); continue
    for l in open(f[0]):
        try:d=json.loads(l)
        except: continue
        ts=d.get('timestamp')
        if not ts or not(a<=T(ts)<=b): continue
        m=d.get('message',{})
        c=m.get('content')
        if isinstance(c,list):
            for x in c:
                if x.get('type')=='tool_use' and x['name']=='AskUserQuestion':
                    print(ts[5:16],'ASK',json.dumps(x['input'])[:500])
                if x.get('type')=='text' and m.get('role')=='user' and d.get('type')=='user': print(ts[5:16],'USER',x['text'][:300].replace('\n',' '))
        elif isinstance(c,str) and d.get('type')=='user' and not d.get('isSidechain'): print(ts[5:16],'USER',c[:300].replace('\n',' '))
