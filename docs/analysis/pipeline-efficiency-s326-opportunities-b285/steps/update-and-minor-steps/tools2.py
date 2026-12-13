import json,glob,re,collections
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
PULL=['7246b222','2986f781','88acdcb9','baa96622','c9254ff9','d7422473','24f1dbef','6c552b05','2815f37b','330ffe91','90d123aa','2628286f','fff25cf9','e9681866','5c7f1775','3db524ea']
H=collections.Counter();dec=0;writes=0;rd=collections.Counter();advr=0
for s in PULL:
    f=glob.glob(P+s+'*.jsonl')[0];tu={};err=set()
    for l in open(f):
        d=json.loads(l);m=d.get('message')
        if not isinstance(m,dict) or not isinstance(m.get('content'),list): continue
        for b in m['content']:
            if not isinstance(b,dict): continue
            if b.get('type')=='tool_use': tu[b['id']]=b
            elif b.get('type')=='tool_result' and b.get('is_error'): err.add(b['tool_use_id'])
    for i,b in tu.items():
        if i in err: continue
        H[b['name']]+=1;inp=b['input']
        s_=json.dumps(inp)
        if b['name']=='Bash' and 'pull-decisions.tsv' in s_ and ('>>' in s_ or 'open(' in s_ or 'append' in s_): dec+=1
        if b['name'] in('Write','Edit'): writes+=1
        if b['name']=='Read':
            fp=inp.get('file_path','')
            if 'ai-dlc-update/SKILL' in fp: rd['update SKILL.md']+=1
            elif 'ai-dlc-update/' in fp: rd['update other']+=1
            elif '/.claude/skills/ai-dlc/' in fp: rd['consumer ai-dlc skill/ext']+=1
            else: rd['other']+=1
print(H.most_common(12));print('pull-decisions append cmds',dec,'Write/Edit',writes);print(rd)
