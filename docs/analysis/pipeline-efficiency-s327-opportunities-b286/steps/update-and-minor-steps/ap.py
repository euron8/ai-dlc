import json,glob,os,re,datetime
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
def p(x): return datetime.datetime.fromisoformat(x.replace('Z','+00:00')).timestamp()
tot1=[]
for s in ['3b0d6a60','fd75c98a','a7434904','5887f9ab','5f81c28a','27964268','7b562f0e','81b2c807','6611cc51']:
    uses={};res={};notes={}
    for l in open(glob.glob(P+s+'*.jsonl')[0]):
        r=json.loads(l);t=r.get('timestamp','')
        if r.get('type')=='queue-operation':
            for i in re.findall(r'<tool-use-id>([^<]+)</tool-use-id>',r.get('content') or ''): notes.setdefault(i,t)
        c=(r.get('message') or {}).get('content') if isinstance(r.get('message'),dict) else None
        if isinstance(c,str): c=[{'type':'text','text':c}]
        for x in c or []:
            if x.get('type')=='tool_use': uses[x['id']]=(t,x['name'],x['input'])
            elif x.get('type')=='tool_result':
                v=x.get('content'); v=' '.join(y.get('text','') for y in v if isinstance(y,dict)) if isinstance(v,list) else str(v); res[x['tool_use_id']]=(t,v)
            elif x.get('type')=='text' and r.get('type')=='user':
                for i in re.findall(r'<tool-use-id>([^<]+)</tool-use-id>',x['text']): notes.setdefault(i,t)
    out=[]
    for i,(t,n,inp) in uses.items():
        c=inp.get('command','')
        if n=='Bash' and re.search(r'pull\.sh"?\s+apply',c) and not re.search(r'until grep|while ! grep',c):
            e=notes.get(i) if inp.get('run_in_background') else res.get(i,(None,))[0]
            if not e: e=res.get(i,(t,))[0]
            if not t or not e: continue
            d=(p(e)-p(t))/60
            out.append((t[11:19],round(d,1),(re.search(r'>\s*"?\S*?([\w.-]+\.(out|txt|log))',c) or [0,''])[1]))
    print(s,out)
