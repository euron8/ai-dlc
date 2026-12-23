import json,glob,re,os,sys,datetime as dt
B=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
f=glob.glob(B+'fb59fa3a*.jsonl')[0]
R=[json.loads(l) for l in open(f)]
res={}
for r in R:
    m=r.get('message') or {}
    if isinstance(m.get('content'),list):
        for c in m['content']:
            if c.get('type')=='tool_result':
                t=c.get('content');
                if isinstance(t,list): t=' '.join(x.get('text','') for x in t if isinstance(x,dict))
                res[c['tool_use_id']]=(c.get('is_error',False),str(t),r.get('timestamp'))
out=open(sys.argv[1],'w')
for r in R:
    ts=r.get('timestamp','')
    if not ('2026-12-13T03:00'<ts<'2026-12-13T13:40'): continue
    m=r.get('message') or {}; c=m.get('content')
    if r.get('type')=='user' and isinstance(c,str):
        out.write('%s USER %s\n'%(ts[11:19],c[:250].replace('\n',' ')))
    elif r.get('type')=='user' and isinstance(c,list):
        for x in c:
            if x.get('type')=='text' and not r.get('isMeta'): out.write('%s UTXT %s\n'%(ts[11:19],x['text'][:200].replace('\n',' ')))
    elif r.get('type')=='attachment':
        a=r.get('attachment',{})
        if a.get('type')=='queued_command' and str((a.get('origin') or {})).find('human')>=0: out.write('%s QUEUED %s\n'%(ts[11:19],str(a.get('prompt'))[:250]))
    elif r.get('type')=='system' and r.get('subtype')=='compact_boundary': out.write('%s COMPACT\n'%ts[11:19])
    elif r.get('type')=='assistant' and isinstance(c,list):
        for x in c:
            if x.get('type')=='tool_use':
                err,t,rt=res.get(x['id'],(None,'',ts))
                i=x.get('input',{})
                n=x['name']
                if n=='Agent': s='%s | %s'%(i.get('subagent_type'),i.get('description'))
                elif n=='AskUserQuestion': s=json.dumps(i)[:1800]+' => '+t[:600]
                elif n=='Bash': s=i.get('command','')[:220].replace('\n',' ')
                elif n in('Read','Edit','Write'): s=i.get('file_path','').replace('/Users/n8/git/graph/','')
                else: s=json.dumps(i)[:150]
                flag='ERR ' if err else ''
                extra=''
                if err: extra=' >> '+t[:200].replace('\n',' ')
                elif n=='Bash' and re.search('gate-run|validate|git commit|wait-for|label-source|pause|FAIL',s): extra=' >> '+t[-200:].replace('\n',' ')
                out.write('%s-%s %s%s %s%s\n'%(ts[11:19],(rt or ts)[11:19],flag,n,s,extra))
            elif x.get('type')=='text' and x.get('text','').strip():
                out.write('%s SAY %s\n'%(ts[11:19],x['text'][:200].replace('\n',' ')))
