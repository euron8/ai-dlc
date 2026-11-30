import json,re,collections
exec(open('/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-review.fvNj6b/cost.py').read().split("sp=[json")[0])
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
rs=[s for s in sp if s['sprint']==324 and '2026-11-29T00:15'<=s['start']<'2026-11-29T13:40']
rules=[('overlay',r'overlay'),('editor',r'editor|web toast'),('server',r'server'),('capital',r'capital'),('p2-shared-review/QA',r'adversary-p2 rework|re-validate approved p2'),
('adversary',r'Adversary pass|adversarial review'),('party-dispatch',r'Dispatch party'),('gate',r'Gate|Re-adjudicate|Gate-repair'),('analyst',r'Collate|sweep'),
('remediator-docs',r'Remediator|remediator|COs|HODL|Close remaining|planning repairs|ceiling|MATIC|Reword|Amend')]
seatre=re.compile(r'part \d+|cross',re.I)
agg=collections.defaultdict(lambda:[0,0.0,0.0,0.0,collections.Counter()])
for s in rs:
    if seatre.search(s['description']) and s['role'] in('architect','tea','pm','qa','dev'): continue
    lab='other'
    for n,p in rules:
        if re.search(p,s['description']): lab=n;break
    if lab=='gate' and 'Gate-repair' in s['description']: lab='gate-repair(915+1+16+21)'
    c1,c5,ct=cost(units[s['unit']])
    a=agg[lab];a[0]+=1;a[1]+=s['minutes'];a[2]+=c1;a[3]+=c5;a[4][s['role']]+=1
for k,a in sorted(agg.items()): print('%-26s n=%2d span-min=%5.1f 1h=$%5.1f 5m=$%5.1f %s'%(k,a[0],a[1],a[2],a[3],dict(a[4])))
