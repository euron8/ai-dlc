import json,sys
# usage: timeline.py transcript out.tsv  -- one row per executed/attempted tool_use with paired result status
P=sys.argv[1]; OUT=sys.argv[2]
uses={}; rows=[]; order=[]
with open(P) as f:
    for l in f:
        d=json.loads(l); t=d.get('type')
        if t=='assistant':
            m=d['message']; ts=d['timestamp']; model=m.get('model')
            if not isinstance(m.get('content'),list): continue
            for b in m['content']:
                if b.get('type')=='tool_use':
                    inp=b['input']; nm=b['name']
                    if nm=='Bash': key=inp.get('command','')
                    elif nm=='Agent': key=(inp.get('subagent_type') or '')+'|'+(inp.get('description') or '')+'|'+(inp.get('prompt') or '')[:200]
                    else: key=json.dumps(inp)[:300]
                    uses[b['id']]=dict(ts=ts,name=nm,key=key.replace('\n',' \\n ')[:600],model=model,res=None,err=None,rts=None)
                    order.append(b['id'])
        elif t=='user':
            m=d['message']
            if isinstance(m.get('content'),list):
                for b in m['content']:
                    if b.get('type')=='tool_result' and b['tool_use_id'] in uses:
                        u=uses[b['tool_use_id']]; c=b.get('content')
                        if isinstance(c,list): c=' '.join(x.get('text','') for x in c if isinstance(x,dict))
                        u['res']=(c or '')[:300].replace('\n',' \\n '); u['err']=bool(b.get('is_error')); u['rts']=d['timestamp']
with open(OUT,'w') as o:
    for i in order:
        u=uses[i]
        o.write('\t'.join([u['ts'],u['rts'] or '',u['name'],str(u['err']),u['key'],(u['res'] or '')])+'\n')
print(len(order))
