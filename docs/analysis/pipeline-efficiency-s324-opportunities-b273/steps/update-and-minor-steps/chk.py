import json
from datetime import datetime
S='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
U=[json.loads(l) for l in open(S+'units.jsonl')]
G=[json.loads(l) for l in open(S+'segs.jsonl')]
f=[u for u in U if u['kind']=='lead' and u['sprint']==324 and u.get('skills',{}).get('ai-dlc-update')]
p=lambda x:datetime.fromisoformat(x.replace('Z','+00:00'))
act=sum(g['active'] for u in f for g in G if g['unit']==u['unit'])/3600
wall=sum((p(u['last'])-p(u['first'])).total_seconds() for u in f)/3600
print(len(f),'sessions flagged ai-dlc-update: active %.2f h, span %.2f h'%(act,wall))
