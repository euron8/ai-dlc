import json,glob,os,sys
R=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
f=glob.glob(R+sys.argv[1]+'*.jsonl')[0]
a,b=sys.argv[2:4]; n=int(sys.argv[4])
for l in open(f):
    try:o=json.loads(l)
    except:continue
    t=o.get('timestamp','')
    if t<a or t>b or o.get('type')!='assistant': continue
    for x in o['message'].get('content') or []:
        if isinstance(x,dict) and x.get('type')=='text' and x['text'].strip(): print(t[11:19],x['text'][:n].replace('\n',' '))
