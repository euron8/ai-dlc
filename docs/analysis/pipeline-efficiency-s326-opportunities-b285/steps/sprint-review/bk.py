import json,sys,re
f,t0,t1=sys.argv[1:4]
snap=com=wait=bash=allc=0
for l in open(f):
    d=json.loads(l); ts=d.get('timestamp','')
    if not(t0<=ts<=t1) or d.get('type')!='assistant': continue
    c=d['message'].get('content')
    if not isinstance(c,list): continue
    for b in c:
        if b.get('type')=='tool_use':
            allc+=1
            if b['name']=='Bash':
                bash+=1; cm=b['input'].get('command','')
                if 'snapshot-update.sh' in cm: snap+=1
                if 'git commit' in cm: com+=1
                if 'wait-for-deliverable' in cm: wait+=1
print('toolcalls',allc,'bash',bash,'snapshot-update',snap,'git commit',com,'wait-for-deliverable',wait)
