import json,glob,os,re
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
for s in ['e56cbcad','c0afdac6','666051b8','12199375','a8a5d24b']:
    for f in glob.glob(H+s+'*/subagents/agent-*.jsonl')+glob.glob(H+s+'*.jsonl'):
        for l in open(f):
            if 'admission: REFUSED' not in l: continue
            r=json.loads(l)
            if r.get('type')!='user': continue
            c=r['message'].get('content')
            if not isinstance(c,list): continue
            for b in c:
                if b.get('type')=='tool_result':
                    t=b.get('content'); t=' '.join(x.get('text','') for x in t if isinstance(x,dict)) if isinstance(t,list) else str(t)
                    if 'admission: REFUSED' in t:
                        i=t.find('admission: REFUSED')
                        print(r['timestamp'][5:19],f.split('/')[-1][:20],t[max(0,i-120):i+330].replace('\n',' | '))
                        print()
