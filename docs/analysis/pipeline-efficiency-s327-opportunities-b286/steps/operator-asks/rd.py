import json,glob,os,collections
for s in ['fb59fa3a','4eb4a9a3','3616ea71','41f7cec6','e295338f']:
    c=collections.Counter();calls={};ok=set()
    for f in glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/%s*.jsonl'%s)):
        for l in open(f):
            y=json.loads(l);m=(y.get('message') or {}).get('content')
            if not isinstance(m,list):continue
            for b in m:
                if y.get('type')=='assistant' and b.get('type')=='tool_use':
                    i=json.dumps(b.get('input'))
                    for k in ('rule-11.md','rule-3.md','_gate-procedures.md'):
                        if k in i and b['name']!='AskUserQuestion': calls[b['id']]=k
                if y.get('type')=='user' and b.get('type')=='tool_result' and not b.get('is_error'): ok.add(b['tool_use_id'])
    for i,k in calls.items():
        if i in ok:c[k]+=1
    print(s,dict(c))
