import json,glob,os
R=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
segs=[json.loads(l) for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/segs.jsonl')]
for r in segs:
    if r['sprint']==325 and r['step']=='retro' : print(r['unit'][:8],r['first'],r['last'])
