import json,glob,os,collections
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
for SPR in (324,325,326):
    sess=set()
    for l in open(O+'spawns.jsonl'):
        r=json.loads(l)
        if r['sprint']==SPR: sess.add(r['sess'][:8])
    files=[f for f in glob.glob(H+'*.jsonl') if f.split('/')[-1][:8] in sess]
    ok=0; err=0; bytes_ok=0; lines_ok=0; pend={}; byf=collections.Counter()
    for f in files:
        pend={}
        for l in open(f):
            try: r=json.loads(l)
            except: continue
            c=(r.get('message') or {}).get('content')
            if not isinstance(c,list): continue
            for b in c:
                if b.get('type')=='tool_use' and b['name']=='Read':
                    fp=b['input'].get('file_path','')
                    if fp.endswith('steps/implementation.md'): pend[b['id']]=b['input']
                if b.get('type')=='tool_result' and b.get('tool_use_id') in pend:
                    t=b.get('content'); t=' '.join(x.get('text','') for x in t if isinstance(x,dict)) if isinstance(t,list) else str(t)
                    if b.get('is_error') or 'hook error' in t[:200] or 'denied' in t[:120].lower(): err+=1
                    else: ok+=1; bytes_ok+=len(t); 
    print(SPR,'lead files',len(files),'impl.md Reads ok',ok,'denied/err',err,'bytes returned',bytes_ok)
