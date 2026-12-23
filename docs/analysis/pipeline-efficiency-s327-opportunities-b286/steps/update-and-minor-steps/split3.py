import json,glob,os,re,datetime,collections
D=os.path.dirname(os.path.abspath(__file__))
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
def p(x): return datetime.datetime.fromisoformat(x.replace('Z','+00:00')).timestamp()
S=['3b0d6a60','fd75c98a','a7434904','5887f9ab','5f81c28a','27964268','7b562f0e','81b2c807','6611cc51']
res=json.load(open(D+'/pulls.json'))
END={r['s']:r['merge'] for r in res}
END['6611cc51']='12-23T04:54:25'
tot=collections.Counter()
for s in S:
    f=glob.glob(P+s+'*.jsonl')[0]
    uses={};res_={};notes={};stamps=[]
    for l in open(f,errors='replace'):
        try:r=json.loads(l)
        except: continue
        t=r.get('timestamp')
        if not t: continue
        if r.get('type') in('assistant','user'): stamps.append(t)
        if r.get('type')=='queue-operation':
            for i in re.findall(r'<tool-use-id>([^<]+)</tool-use-id>',r.get('content') or ''): notes.setdefault(i,t)
        c=(r.get('message') or {}).get('content')
        if isinstance(c,str): c=[{'type':'text','text':c}]
        if not isinstance(c,list): continue
        for b in c:
            if not isinstance(b,dict): continue
            if b.get('type')=='tool_use': uses[b['id']]=(t,b['name'],b.get('input') or {})
            elif b.get('type')=='tool_result': res_[b['tool_use_id']]=t
            elif b.get('type')=='text' and r.get('type')=='user':
                for i in re.findall(r'<tool-use-id>([^<]+)</tool-use-id>',b['text']): notes.setdefault(i,t)
    first=p(min(stamps)); end=p('2026-'+END[s]+'Z')
    iv=[]
    order={'deliver':0,'apply':1,'self-update-push':2,'gate':3,'other push':4,'other tool':5}
    for i,(t,n,inp) in uses.items():
        c=inp.get('command','') or inp.get('code','') or ''
        bg=inp.get('run_in_background')
        e=notes.get(i) if bg else res_.get(i)
        if not e: e=res_.get(i)
        if not e: continue
        m=re.search(r'pull\.sh"?\s+(apply|deliver|gate|resolve|finish)',c)
        if n=='Monitor' or re.search(r'until grep|while ! grep',c): continue
        if 'self-update-push.sh' in c: k='self-update-push'
        elif m: k={'resolve':'gate','finish':'finish'}.get(m.group(1),m.group(1))
        elif re.search(r'git (-C \S+ )?push',c): k='other push'
        elif n=='Bash' and bg: k='other bg'
        else: k='other tool'
        iv.append((max(p(t),first),min(p(e),end),k))
    pri=['deliver','self-update-push','apply','gate','finish','other push','other bg','other tool']
    pts=sorted({first,end}|{a for a,b,k in iv if first<a<end}|{b for a,b,k in iv if first<b<end})
    c=collections.Counter()
    for a,b in zip(pts,pts[1:]):
        act=[k for x,y,k in iv if x<=a and y>=b]
        k=min(act,key=pri.index) if act else 'no command running (model or operator)'
        c[k]+=(b-a)/60
    tot.update(c)
    print(s,'total %.0f'%((end-first)/60),{k:round(v,1) for k,v in c.most_common()})
print('ALL %.0f'%sum(tot.values()),{k:round(v,1) for k,v in tot.most_common()})
