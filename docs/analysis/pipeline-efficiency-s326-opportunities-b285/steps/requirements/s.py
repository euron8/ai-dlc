import json,collections
n=collections.Counter()
for f in ('spawns','segs','units'):
  for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/%s.jsonl'%f):
    x=json.loads(l)
    if x.get('sprint')==326 and ('req' in str(x.get('step'))or 'disc' in str(x.get('step')) or 'architect' in str(x.get('step')) or 'stories' in str(x.get('step'))): n[(f,x.get('step'))]+=1
    if x.get('sprint')==325 and 'requirements' in str(x.get('step')): n[('325',f)]+=1
print(n)
