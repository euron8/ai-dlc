import json,re,collections
exec(open('cost.py').read().split("sp=[json")[0])
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
def pop(sprint):
    if sprint==324:
        return [s for s in sp if s['sprint']==324 and '2026-11-29T00:15'<=s['start']<'2026-11-29T13:40']
    return [s for s in sp if s['sprint']==sprint and s['step'] in('sprint-review','gate-validation[sprint-review]')]
for sprint in (321,322,323,324):
    rs=pop(sprint)
    seat=[s for s in rs if re.search(r'(^(architect|tea|pm|qa|dev)[ -]?(\d+|cross)|part \d+|cross)',s['description'],re.I) and s['role'] in('architect','tea','pm','qa','dev')]
    oth=[s for s in rs if s not in seat]
    def tot(L):
        a=[0,0,0,0]
        for s in L:
            c1,c5,ct=cost(units[s['unit']]); a[0]+=1;a[1]+=s['minutes'];a[2]+=c1;a[3]+=c5
        return a
    print(sprint,'seats',[round(x,1) for x in tot(seat)],'other',[round(x,1) for x in tot(oth)])
    if sprint==324:
        for r in ('architect','tea','pm','qa','dev'):
            L=[s for s in seat if s['role']==r]; print('  ',r,[round(x,1) for x in tot(L)])
    print('   sample other desc:',collections.Counter(s['description'][:30] for s in oth).most_common(4))
