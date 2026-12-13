import json, glob, os
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
rows=[json.loads(l) for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/spawns.jsonl')]
for role in ('adversary','qa','dev','remediator'):
    row=[r for r in rows if r['sprint']==326 and r['role']==role][0]
    f=glob.glob(P+row['sess']+'*/subagents/'+row['unit']+'.jsonl')[0]
    for line in open(f):
        r=json.loads(line)
        if r.get('type')=='api-request-shape':
            tl=r['shape']['tools']; print(role,len(json.dumps(tl)),[(t.get('name'),len(json.dumps(t))) for t in tl]); break
