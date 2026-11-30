import json,sys
f=sys.argv[1]
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'+f
calls={}
for l in open(P):
    try:o=json.loads(l)
    except: continue
    ts=o.get('timestamp','')
    c=o.get('message',{}).get('content')
    if not isinstance(c,list): continue
    for b in c:
        if b.get('type')=='tool_use' and b['name']=='Bash' and 'sprint-integration-check' in b['input'].get('command','') and 'grep' not in b['input'].get('command','')[:20]:
            calls[b['id']]=(ts,b['input']['command'])
        elif b.get('type')=='tool_result' and b['tool_use_id'] in calls:
            ts0,cmd=calls[b['tool_use_id']]
            cc=b.get('content')
            if isinstance(cc,list): cc=' '.join(x.get('text','') for x in cc if isinstance(x,dict))
            i=cmd.find('sprint-integration-check')
            print('##',ts0[5:19],'->',ts[11:19],'|',cmd[max(0,i-20):i+120].replace('\n',' '),'\n   ',str(cc)[:260].replace('\n',' | '))
