import json,re,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
def cat(d,role):
    dl=d.lower()
    if re.search(r'author (story|epic)|^story|epic',dl) and role in('sm','pm','analyst','ux'): return '1 authoring'
    if 'party seat' in dl or 'party' in dl and role!='remediator': return '2 party seats'
    if re.search(r'strateg|tea\b',dl) : return '6 strategy(all)'
    if 'elicit' in dl: return '4 elicitation'
    if 'party' in dl: return '3 party repair'
    return '5 other:'+role
for s in (323,324,325):
    r=[x for x in sp if x['sprint']==s and x['step']=='stories-test-strategy']
    if s==325: r+=[x for x in sp if x['sprint']==325 and x['step']=='route-fresh-start' and '2026-12-04T13:20'<=x['start']<='2026-12-04T14:00']
    c=collections.defaultdict(lambda:[0,0.0])
    for x in r:
        k=cat(x['description'],x['role']);c[k][0]+=1;c[k][1]+=x['usd']
    print(s,len(r),'$%.1f'%sum(x['usd'] for x in r))
    for k,v in sorted(c.items()): print('   %-26s n=%3d $%6.1f'%(k,*v))
    if s==324:
        import collections as C
        print(C.Counter(re.sub(r'\d+','N',x['description'])[:40] for x in r).most_common(40))
