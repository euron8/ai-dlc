import json,glob,re,sys,os
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
sess=sys.argv[1].split(','); pat=re.compile(sys.argv[2],re.I); a=sys.argv[3]; b=sys.argv[4]; kinds=sys.argv[5] if len(sys.argv)>5 else 'at'
w=int(sys.argv[6]) if len(sys.argv)>6 else 260
mx=int(sys.argv[7]) if len(sys.argv)>7 else 40
n=0
for s in sess:
    for f in glob.glob(H+s+'*.jsonl'):
        for l in open(f):
            try: r=json.loads(l)
            except: continue
            ts=r.get('timestamp','')
            if not(a<=ts<=b): continue
            t=r.get('type')
            txts=[]
            if t=='assistant' and 'a' in kinds:
                for x in r['message'].get('content',[]) if isinstance(r['message'].get('content'),list) else []:
                    if x.get('type')=='text': txts.append(('A',x['text']))
            if t=='user' and 'u' in kinds:
                c=r['message'].get('content')
                if isinstance(c,str): txts.append(('U',c))
                elif isinstance(c,list):
                    for x in c:
                        if x.get('type')=='text': txts.append(('U',x['text']))
            for k,tx in txts:
                m=pat.search(tx)
                if m:
                    i=m.start(); print(ts[5:19],s[:8],k,tx[max(0,i-w//3):i+w].replace('\n',' ')); n+=1
                    if n>=mx: sys.exit()
