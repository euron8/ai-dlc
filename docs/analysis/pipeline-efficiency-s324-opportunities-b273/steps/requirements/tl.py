import json,sys,os,re
f=sys.argv[1]; lo=sys.argv[2]; hi=sys.argv[3]
res={}
rows=[]
for l in open(f):
    try:o=json.loads(l)
    except: continue
    ts=o.get('timestamp')
    if not ts or ts<lo or ts>hi: continue
    t=o.get('type')
    m=o.get('message') or {}
    c=m.get('content')
    if t=='user':
        if isinstance(c,str):
            rows.append((ts,'HUMAN',c[:300].replace('\n',' ')));continue
        for b in c or []:
            if b.get('type')=='text':
                rows.append((ts,'HUMANTXT',b['text'][:300].replace('\n',' ')))
            elif b.get('type')=='tool_result':
                res[b.get('tool_use_id')]=(ts,b.get('is_error'),str(b.get('content'))[:200].replace('\n',' '))
    elif t=='assistant':
        for b in c or []:
            if b.get('type')=='tool_use':
                n=b['name'];i=b.get('input',{})
                if n=='Agent' or n=='Task':
                    rows.append((ts,'SPAWN',(i.get('subagent_type') or '')+' | '+(i.get('description') or '')))
                elif n=='AskUserQuestion':
                    rows.append((ts,'ASK',json.dumps(i)[:700]))
                elif n=='Bash':
                    cmd=i.get('command','')
                    if re.search(r'verdict\.sh|bookkeeping|partition-subject|merge-adversarial|git commit|snapshot-update|wait-for|validate-|seal|answer-capture',cmd):
                        rows.append((ts,'BASH',cmd[:200].replace('\n',' ')))
                elif n=='Read':
                    p=i.get('file_path','')
                    if '/steps/' in p or 'team-roles' in p or '_gate' in p:
                        rows.append((ts,'READ',p.split('.claude/')[-1]+' off=%s'%i.get('offset')))
for r in rows: print(r[0][5:19],r[1],r[2])
