import json,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
n=collections.Counter()
for l in open(O+'segs.jsonl'):
    d=json.loads(l)
    st=d.get('step','')
    if d.get('sprint') in(323,324,325,326) and ('architecture' in st or 'ui-direction' in st or 'requirements' in st or 'stories' in st):
        n[(d['sprint'],st)]+=1
        if d['sprint']>=325 and ('architecture' in st or 'ui-' in st): print(d['sprint'],st,d['unit'][:8],d['first'],d['last'],round(d['active']/60,1),round(d['op_wait']/60,1),d['compactions'],d['humans'],d.get('kind'))
print(sorted(n.items()))
c=collections.Counter()
for l in open(O+'spawns.jsonl'):
    d=json.loads(l)
    if d['sprint'] in(325,326): c[(d['sprint'],d['step'])]+=1
for k,v in sorted(c.items()):print(k,v)
