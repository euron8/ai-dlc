import json,glob,os,re,datetime,collections,subprocess
D=os.path.dirname(os.path.abspath(__file__))
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
def p(x): return datetime.datetime.fromisoformat(x.replace('Z','+00:00')).timestamp()
END={'3b0d6a60':'12-13T03:59:12','fd75c98a':'12-13T05:16:46','a7434904':'12-22T19:03:29','5887f9ab':'12-22T22:19:17','5f81c28a':'12-23T00:15:21','27964268':'12-23T01:43:05','7b562f0e':'12-23T03:25:04','81b2c807':'12-23T04:09:21','6611cc51':'12-23T04:54:25'}
PR={'sonnet':(2,10,.1,4),'opus':(4,20,.2,8)}
T=collections.Counter()
for s,e in END.items():
    recs=[json.loads(l) for l in open(glob.glob(P+s+'*.jsonl')[0])]
    end=p('2026-'+e+'Z')
    uses={};res={};notes={};stamps=[];start=None;usage={}
    for r in recs:
        t=r.get('timestamp')
        if not t: continue
        m=r.get('message') if isinstance(r.get('message'),dict) else {}
        c=m.get('content')
        if start is None and '<command-name>/ai-dlc-update' in str(c): start=p(t)
        if r.get('type')=='queue-operation':
            for i in re.findall(r'<tool-use-id>([^<]+)</tool-use-id>',r.get('content') or ''): notes.setdefault(i,t)
        if r.get('type')=='assistant' and m.get('usage'): usage[m.get('id')]=(p(t),m.get('model'),m['usage'])
        if isinstance(c,str): c=[{'type':'text','text':c}]
        for x in c or []:
            if not isinstance(x,dict): continue
            if x.get('type')=='tool_use': uses[x['id']]=(t,x['name'],x['input'])
            elif x.get('type')=='tool_result':
                v=x.get('content'); v=' '.join(y.get('text','') for y in v if isinstance(y,dict)) if isinstance(v,list) else str(v); res[x['tool_use_id']]=(t,bool(x.get('is_error')),v)
            elif x.get('type')=='text' and r.get('type')=='user':
                for i in re.findall(r'<tool-use-id>([^<]+)</tool-use-id>',x['text']): notes.setdefault(i,t)
    iv=[];calls=0;applies=[]
    for i,(t,n,inp) in uses.items():
        if not(start<=p(t)<=end): continue
        if i in res and not res[i][1]: calls+=1
        c=inp.get('command','')
        e_=notes.get(i) if inp.get('run_in_background') else None
        e_=e_ or (res[i][0] if i in res else None)
        if not e_: continue
        if n=='Monitor' or re.search(r'until grep|while ! grep',c): iv.append((p(t),p(e_),'monitor'));continue
        iv.append((p(t),p(e_),'cmd'))
        if n=='Bash' and re.search(r'(pull\.sh|\$R/pull\.sh|\$\{R\}/pull\.sh)"?\s+apply',c):
            d=(p(e_)-p(t))/60
            if d>0.5: applies.append((t[11:19],round(d,1)))
    # lead message usage in window
    tk=collections.defaultdict(lambda:[0,0,0,0,0])
    for ts,mod,u in usage.values():
        if not(start<=ts<=end): continue
        fam='sonnet' if 'sonnet' in mod else 'opus' if 'opus' in mod else 'local'
        a=tk[fam];a[0]+=u.get('input_tokens',0);a[1]+=u.get('cache_creation_input_tokens',0);a[2]+=u.get('cache_read_input_tokens',0);a[3]+=u.get('output_tokens',0)
        a[4]+=(u.get('cache_creation') or {}).get('ephemeral_5m_input_tokens',0)
    money={}
    for fam,a in tk.items():
        for q in (['sonnet'] if fam!='opus' else ['opus']):
            i_,o,cr,cw=PR[q]
            u1=(a[0]*i_+a[3]*o+a[2]*cr+a[1]*cw)/1e6; u5=(a[0]*i_+a[3]*o+a[2]*cr+a[1]*1.25*i_)/1e6
            k='localeq' if fam=='local' else 'hosted'
            money[k+'1h']=money.get(k+'1h',0)+u1; money[k+'5m']=money.get(k+'5m',0)+u5
    # union of command intervals vs none
    def cover(kinds):
        s_=sorted((max(a,start),min(b,end)) for a,b,k in iv if k in kinds and b>start and a<end); tot=0;cur=None
        for a,b in s_:
            if cur and a<=cur[1]: cur[1]=max(cur[1],b)
            else:
                if cur: tot+=cur[1]-cur[0]
                cur=[a,b]
        return (tot+(cur[1]-cur[0] if cur else 0))/60
    cmd=cover({'cmd','monitor'}); tot=(end-start)/60
    print(s,'start',datetime.datetime.utcfromtimestamp(start).strftime('%H:%M'),'min %.0f cmd %.0f nocmd %.0f'%(tot,cmd,tot-cmd),'calls',calls,'applies',applies,{k:round(v,2) for k,v in money.items()})
    T.update({'min':tot,'cmd':cmd,'calls':calls,'n_apply':len(applies),**money})
print({k:round(v,1) for k,v in T.items()})
# apply outputs surviving
for s in END:
    for f in glob.glob('/private/tmp/claude-501/s/*/scratchpad/apply*'): pass
fs=glob.glob('/private/tmp/claude-501/s/*/scratchpad/*apply*')
print('surviving apply outputs',len(fs))
for f in fs:
    t=open(f,errors='replace').read()
    m=[l[:90] for l in t.split('\n') if re.match(r'(PULL seed|HARD |HARD-|REFUSED|rc=|ASK )',l)]
    print(f.split('/s/')[1],os.path.getsize(f),datetime.datetime.utcfromtimestamp(os.path.getmtime(f)).strftime('%m-%d %H:%M'),m[:3])
G='/Users/n8/git/graph'
for c in ['9c4d3966f','8e0d9440e','72f118fd3','c43f70ebc','a2ea5855c','f8a4ae15b','59f7d313a','ec7dc138d','59be15db6','7b64668ce']:
    n=subprocess.check_output(['git','-C',G,'diff-tree','-r','--no-commit-id','--name-only',c]).decode().split()
    print(c,'files',len(n),'s327-planning',sum('planning-artifacts/s327' in x for x in n),'ctl stamp',sum('.ai-dlc-version' in x for x in n),'owed',sum('owed-deriv' in x for x in n))
# discovery read
for l in open(glob.glob(P+'fb59fa3a*.jsonl')[0]):
    if 'steps/discovery.md' in l:
        r=json.loads(l)
        for x in (r.get('message') or {}).get('content') or []:
            if isinstance(x,dict) and x.get('type')=='tool_use' and 'discovery.md' in json.dumps(x['input']): print('disc',r['timestamp'][5:19],x['name'],json.dumps(x['input'])[:200]); did=x['id']
            if isinstance(x,dict) and x.get('type')=='tool_result' and 'did' in dir() and x.get('tool_use_id')==did: print('disc result err',x.get('is_error'),str(x.get('content'))[:150])
