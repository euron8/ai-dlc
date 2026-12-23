import json, datetime as dt, collections, re
S='/private/tmp/claude-501/s/993211726063/scratchpad/out/'
def t(s): return dt.datetime.fromisoformat(s.replace('Z','+00:00'))
sp=[json.loads(l) for l in open(S+'spawns.jsonl')]
x=sorted([a for a in sp if a['sprint']==327 and a['start']>='2026-12-15T21:14' and (a['step'] in('stories-test-strategy','unjoined','gate-validation[stories-test-strategy]'))],key=lambda a:a['start'])
print(len(x), round(sum(a['usd'] for a in x),1), sorted({a['model_ran'] for a in x}))
cl=[[x[0]]]
for a in x[1:]:
    if (t(a['start'])-max(t(b['end']) for b in cl[-1])).total_seconds()>900: cl.append([a])
    else: cl[-1].append(a)
for c in cl:
    s=min(a['start'] for a in c); e=max(a['end'] for a in c)
    d=collections.Counter(re.sub(r'\b\d+(\.\d+)*\b','#',a['description'])[:45] for a in c)
    print(s[5:16],e[11:16],'n=%d $%.1f amin=%.0f'%(len(c),sum(a['usd'] for a in c),sum(a['minutes'] for a in c)), dict(d.most_common(7)))
