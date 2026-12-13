import json,glob,os,sys
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
f=glob.glob(H+sys.argv[1]+'*.jsonl')[0]; ts0=sys.argv[2]; n=int(sys.argv[3]) if len(sys.argv)>3 else 1800
for l in open(f):
    r=json.loads(l)
    if r.get('timestamp','')[:19]==ts0 and r.get('type')=='assistant':
        for b in r['message']['content']:
            if b.get('type')=='text': print(b['text'][:n])
