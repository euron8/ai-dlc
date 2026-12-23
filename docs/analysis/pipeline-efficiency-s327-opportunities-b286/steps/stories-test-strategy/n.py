import json,glob,os,collections
S='/private/tmp/claude-501/s/993211726063/scratchpad/out/'
sp=[json.loads(l) for l in open(S+'spawns.jsonl')]
x=[a for a in sp if a['sprint']==327 and a['start']>'2026-12-16T01:20']
c=collections.Counter();t=0
for a in x:
    for f in glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/*/subagents/%s.jsonl'%a['unit'])):
        s=open(f).read(); t+=1
        for n,k in (('test-strategy','s327/test-strategy.md'),('stories','s327/stories/story-')):
            if any(('"Read"' in l and k in l) for l in s.split('\n')): c[n]+=1
print('spawns after strategy commit',t,dict(c))
