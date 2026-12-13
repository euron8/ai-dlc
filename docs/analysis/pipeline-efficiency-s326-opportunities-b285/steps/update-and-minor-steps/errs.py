import json,glob,re,collections
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
PULL=['7246b222','2986f781','88acdcb9','baa96622','c9254ff9','d7422473','24f1dbef','6c552b05','2815f37b','330ffe91','90d123aa','2628286f','fff25cf9','e9681866','5c7f1775','3db524ea']
tot=0;att=0;by=collections.Counter()
for s in PULL:
    f=glob.glob(P+s+'*.jsonl')[0];tu={}
    for l in open(f):
        d=json.loads(l);m=d.get('message')
        if not isinstance(m,dict) or not isinstance(m.get('content'),list): continue
        for b in m['content']:
            if not isinstance(b,dict): continue
            if b.get('type')=='tool_use': tu[b['id']]=b['name'];att+=1
            elif b.get('type')=='tool_result' and b.get('is_error'): tot+=1;by[tu.get(b['tool_use_id'],'?')]+=1
print('attempted',att,'error results',tot,by.most_common(6))
