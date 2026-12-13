import json,sys,glob,os
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
for s in sys.argv[1:]:
    f=glob.glob(P+s+'*.jsonl')[0]
    for l in open(f):
        try: r=json.loads(l)
        except: continue
        m=r.get('message') or {}
        c=m.get('content')
        if not isinstance(c,list): continue
        for b in c:
            if b.get('type')=='tool_use' and b['name']=='Bash' and 'dispatch-story' in json.dumps(b['input']):
                print(s[:8],r['timestamp'][:19],b['input'].get('command','')[:230].replace('\n',' '))
