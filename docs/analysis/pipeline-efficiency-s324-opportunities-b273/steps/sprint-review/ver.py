import json
P='/Users/n8/.claude/projects/-Users-n8-git-graph/666051b8-2c10-44a4-9995-92e2778e6991.jsonl'
n=0
for l in open(P):
    try:o=json.loads(l)
    except: continue
    c=o.get('message',{}).get('content')
    if not isinstance(c,list): continue
    for b in c:
        if b.get('type')=='tool_use' and b['name']=='Bash' and 'check-sprint-review-verdicts.sh' in b['input'].get('command',''):
            n+=1; print(o['timestamp'][5:19], b['input']['command'][:150].replace('\n',' '))
print('bash calls',n)
