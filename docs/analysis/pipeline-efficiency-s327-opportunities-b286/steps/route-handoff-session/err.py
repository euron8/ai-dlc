import json,glob,collections,re
R='/Users/n8/.claude/projects/-Users-n8-git-graph/'
O='/private/tmp/claude-501/s/993211726063/scratchpad/route-handoff.Ri0965/'
tot=collections.Counter(); ex={}; hlp=0
for s in map(json.loads,open(O+'ev.jsonl')):
    if s['sprint']!=327 or 'ai-dlc' not in s['skills']: continue
    ids={}
    for l in open(glob.glob(R+s['sess']+'.jsonl')[0]):
        r=json.loads(l); m=r.get('message') if isinstance(r.get('message'),dict) else {}
        c=m.get('content')
        if not isinstance(c,list): continue
        for b in c:
            if b.get('type')=='tool_use' and b['name']=='Bash' and 'snapshot-update' in b['input'].get('command',''): ids[b['id']]=b['input']['command']
            if b.get('type')=='tool_result' and b.get('tool_use_id') in ids and b.get('is_error'):
                t=b['content'] if isinstance(b['content'],str) else json.dumps(b['content'])
                k=re.sub(r'\s+',' ',t)
                m2=re.search(r'(PreToolUse:\w+ hook error.{0,60}|budget.{0,50}|unknown.{0,40}|not found.{0,40}|no match.{0,40}|refus.{0,60}|conservation.{0,40}|matches \d+.{0,30}|usage.{0,40})',k,re.I)
                key=re.sub(r'\d+','N',m2.group(1) if m2 else k[:60])[:70]
                tot[key]+=1
print(sum(tot.values()),tot.most_common(14))
