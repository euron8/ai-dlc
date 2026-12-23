import json, glob, os, re
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
for f in glob.glob(P+'*.jsonl'):
    use={}
    for l in open(f):
        if 'AskUserQuestion' not in l and 'tool_result' not in l: continue
        d=json.loads(l); ts=d.get('timestamp','')
        c=(d.get('message') or {}).get('content')
        if not isinstance(c,list): continue
        for b in c:
            if not isinstance(b,dict): continue
            if b.get('type')=='tool_use' and b.get('name')=='AskUserQuestion' and '2026-12-15T21'<ts<'2026-12-23T06': use[b['id']]=(ts,b['input'])
            if b.get('type')=='tool_result' and b.get('tool_use_id') in use and not b.get('is_error'):
                a,inp=use.pop(b['tool_use_id'])
                r=b.get('content'); r=r if isinstance(r,str) else ' '.join(x.get('text','') for x in r if isinstance(x,dict))
                for q in inp['questions']:
                    i=r.find('"'+q['question'][:80])
                    m=re.search(r'="([^"]{1,120})"',r[i:i+len(q['question'])+300] if i>=0 else '')
                    print(a[5:16],'hdr=',q.get('header'),'| chose:',m.group(1) if m else '?','| opts:',' / '.join(o['label'][:45] for o in q['options']))
