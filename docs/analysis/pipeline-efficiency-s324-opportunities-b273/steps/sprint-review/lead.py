import json,sys,re
# usage: lead.py file start end
f,st,en=sys.argv[1:4]
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
calls={};res={}
order=[]
for l in open(P+f):
    try: o=json.loads(l)
    except: continue
    ts=o.get('timestamp','')
    m=o.get('message',{})
    c=m.get('content')
    if not isinstance(c,list): continue
    for b in c:
        if b.get('type')=='tool_use' and st<=ts<en:
            calls[b['id']]=(ts,b['name'],b['input']);order.append(b['id'])
        elif b.get('type')=='tool_result':
            cc=b.get('content')
            if isinstance(cc,list): cc=' '.join(x.get('text','') for x in cc if isinstance(x,dict))
            res[b['tool_use_id']]=(b.get('is_error'),str(cc)[:300],ts)
out=[]
for i in order:
    ts,n,inp=calls[i]
    r=res.get(i,(None,'',''))
    if n=='Bash': d=inp.get('command','')[:170].replace('\n',' ')
    elif n=='Agent': d=(inp.get('subagent_type') or '')+'|'+(inp.get('description') or '')+'|bg=%s'%inp.get('run_in_background')
    elif n in('Read',): d=inp.get('file_path','')[-80:]+' off=%s'%inp.get('offset')
    else: d=json.dumps(inp)[:150]
    out.append(f"{ts[11:19]} {n} {'ERR ' if r[0] else ''}{d} => {r[2][11:19]}")
print('\n'.join(out))
