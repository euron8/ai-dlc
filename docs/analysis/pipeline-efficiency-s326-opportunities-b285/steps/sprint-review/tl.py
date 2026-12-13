import json,re,sys
f=sys.argv[1]; t0=sys.argv[2]; t1=sys.argv[3]
KW=re.compile(r'sprint-integration-check|sprint-review-seats|wait-for-deliverable|gate-run|merge-adversarial|git commit|git push|gh pr|validate-handoff|check-sprint-review|snapshot-update|handoff|merge-adversarial-shards')
for l in open(f):
    d=json.loads(l); ts=d.get('timestamp','')
    if not(t0<=ts<=t1): continue
    ty=d.get('type')
    if ty=='system' and d.get('subtype')=='compact_boundary':
        print(ts[11:19],'COMPACT'); continue
    m=d.get('message')
    if not isinstance(m,dict): continue
    c=m.get('content')
    if ty=='user':
        if isinstance(c,str): print(ts[11:19],'USER:',c[:300].replace('\n',' '))
        elif isinstance(c,list):
            for b in c:
                if b.get('type')=='text' and not d.get('isMeta'):
                    print(ts[11:19],'USERTXT:',b['text'][:300].replace('\n',' '))
    elif ty=='assistant' and isinstance(c,list):
        for b in c:
            if b.get('type')=='tool_use':
                i=b['input']; n=b['name']
                if n=='Agent' or n=='Task':
                    print(ts[11:19],'AGENT',i.get('subagent_type'),'|',i.get('description'),'| bg',i.get('run_in_background'))
                elif n=='AskUserQuestion': print(ts[11:19],'ASK',json.dumps(i)[:400])
                elif n=='Bash':
                    cm=i.get('command','')
                    if KW.search(cm): print(ts[11:19],'BASH',cm[:220].replace('\n',' '))
                elif n=='SendMessage': print(ts[11:19],'SEND',json.dumps(i)[:200])
