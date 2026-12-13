import json,sys
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
for s in sys.argv[1:]:
    import glob
    f=glob.glob(P+s+'*.jsonl')[0]
    n=0
    for l in open(f):
        d=json.loads(l); m=d.get('message')
        if not isinstance(m,dict): continue
        c=m.get('content')
        if isinstance(c,str): print(s[:8],d.get('type'),c[:160].replace('\n',' ')); n+=1
        elif isinstance(c,list):
            for b in c:
                if b.get('type')=='text' and d.get('type')=='user': print(s[:8],'U',b['text'][:160].replace('\n',' ')); n+=1
                if b.get('type')=='tool_use' and b['name']=='Bash': print(s[:8],'B',b['input'].get('command','')[:140].replace('\n',' ')); n+=1
        if n>14: break
