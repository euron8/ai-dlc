import json,glob,os,sys
R=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
f=glob.glob(R+sys.argv[1]+'*.jsonl')[0]
last=[]
for l in open(f):
    try:o=json.loads(l)
    except:continue
    if o.get('type')=='assistant':
        c=o['message'].get('content')
        if isinstance(c,list):
            for x in c:
                if x.get('type')=='text' and len(x['text'])>300: last.append((o['timestamp'],x['text']))
t,x=last[-1]; print(t); print(x[:int(sys.argv[2])])
