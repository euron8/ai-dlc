import json,glob,os,sys
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
s=sys.argv[1]; lo=sys.argv[2]; hi=sys.argv[3]
f=glob.glob(H+s+'*.jsonl')[0]
for l in open(f):
    try: r=json.loads(l)
    except: continue
    ts=r.get('timestamp')
    if not ts or ts<lo or ts>hi: continue
    typ=r.get('type'); m=r.get('message') or {}; c=m.get('content')
    out=''
    if isinstance(c,str): out=c[:260]
    elif isinstance(c,list):
        for b in c:
            if b.get('type')=='text': out+=b['text'][:260]
            elif b.get('type')=='tool_use': out+='TOOL '+b['name']+' '+json.dumps(b['input'])[:200]
            elif b.get('type')=='tool_result':
                t=b.get('content'); t=' '.join(x.get('text','') for x in t if isinstance(x,dict)) if isinstance(t,list) else str(t); out+='RES '+t[:160]
    else: out=json.dumps(r)[:200]
    print(ts[11:19],typ,r.get('subtype',''),out.replace('\n',' ')[:300])
