import json,glob,os,re,collections
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
for s in ['038453ec','f22e84bc','3e4039cc','e0e421e9','45a68cea','822ff83c']:
    f=glob.glob(H+s+'*.jsonl')[0]
    c=collections.Counter(); ex={}
    for l in open(f):
        try: r=json.loads(l)
        except: continue
        m=r.get('message') or {}
        cc=m.get('content')
        if not isinstance(cc,list): continue
        for b in cc:
            if b.get('type')=='tool_use' and b['name']=='Bash':
                cmd=b['input'].get('command','')
                for k in ('validate-held-stories','list-edges','dispatch-story.sh','story-transition.sh','suite-admission','gate-transition.sh','wait-for-deliverable'):
                    if k in cmd: c['call:'+k]+=1
            if b.get('type')=='tool_result':
                t=b.get('content'); t=' '.join(x.get('text','') for x in t if isinstance(x,dict)) if isinstance(t,list) else str(t)
                for k in ('UNBLOCKED','HOLD-UNEVALUABLE','MISSING-HOLD','UNDECLARED-HOLD','UNACCOUNTED','NO-PROBE'):
                    if k in t: c['res:'+k]+=1; ex.setdefault(k,(r.get('timestamp','')[:19],t[t.find(k)-60:t.find(k)+160].replace('\n',' ')))
    print(s,dict(c))
    for k,v in ex.items(): print('   ',k,v)
