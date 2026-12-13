import json,glob,re,sys
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
s=sys.argv[1]
f=glob.glob(P+s+'*.jsonl')[0];n=0
for l in open(f):
    d=json.loads(l);m=d.get('message')
    if not isinstance(m,dict) or d.get('type')!='assistant' or not isinstance(m.get('content'),list): continue
    for b in m['content']:
        if b.get('type')=='text' and re.search(r'apply',b['text']) and len(b['text'])>60:
            print((d.get('timestamp') or '')[11:16],b['text'][:330].replace('\n',' ')); n+=1
    if n>=int(sys.argv[2]): break
