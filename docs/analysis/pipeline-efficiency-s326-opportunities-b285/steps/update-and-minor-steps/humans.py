import json,re,glob
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
S=['7246b222','2986f781','88acdcb9','baa96622','c9254ff9','d7422473','24f1dbef','6c552b05','248b28d9','2815f37b','330ffe91','90d123aa','2628286f','fff25cf9','e9681866','5c7f1775','3db524ea']
tot=0;inv=0
for s in S:
    f=glob.glob(P+s+'*.jsonl')[0]; h=0;i=0;texts=[]
    for l in open(f):
        d=json.loads(l)
        if d.get('type')!='user' or d.get('isSidechain'): continue
        m=d.get('message',{}); c=m.get('content')
        t=c if isinstance(c,str) else ' '.join(b.get('text','') for b in c if isinstance(b,dict) and b.get('type')=='text') if isinstance(c,list) else ''
        if not t.strip() or 'tool_result' in json.dumps(c)[:60]: continue
        if t.startswith('Base directory') or '<system-reminder>' in t[:30] or 'task-notification' in t[:40] or 'local-command' in t[:30]: continue
        if '<command-name>/ai-dlc-update' in t: i+=1
        h+=1; texts.append(t[:70].replace('\n',' '))
    tot+=h;inv+=i
    print(s,'humans',h,'invocations',i,texts[:6])
print(tot,inv)
