import json,collections,glob,os,re
D='/private/tmp/claude-501/s/993211726063/scratchpad/tokens-subagent.W32KnP/'
R=[json.loads(l) for l in open(D+'spawns_x.jsonl')]
x=[r for r in R if r['sprint']==327]
G='/Users/n8/git/graph/_bmad-output/planning-artifacts/s327/rounds/'
for f in ['stories-p1/12.brief']: print(open(G+f).read()[:2600])
ds=sorted(os.listdir(G)); print('ROUNDS',len(ds),ds)
for p in ['adversary|stories-test-strategy|cross','adversary|requirements|','adversary|architecture|shard','remediator|stories-test-strategy|Repair shard','remediator|requirements|lane','remediator|stories-test-strategy|Fan-in','adversary|stories-test-strategy|Elicitation','pm|architecture|','architect|architecture|','stories-p3-dispatcher||']:
    ro,st,k=p.split('|')
    m=[r for r in x if r['role']==ro and (not st or r['step']==st) and k.lower() in r['description'].lower()]
    if not m: print(p,'none');continue
    r=m[0]; print('=== ',p,len(m),r['description'],r['model_ran'],r['effort_bound'],'calls',len(r['calls']),'usd',r['usd'])
    print(r['brief'][:600])
    c=collections.Counter()
    for t in r['tools']:
        if t[0]!='Read' or t[5]: continue
        c[t[1].replace('/Users/n8/git/graph/','')[-80:]]+=t[4] or 0
    print(c.most_common(6))
    m2=re.search(r'Brief: (\S+)',r['brief'])
    if m2 and os.path.exists('/Users/n8/git/graph/'+m2.group(1)): print('BRIEFFILE',os.path.getsize('/Users/n8/git/graph/'+m2.group(1)),open('/Users/n8/git/graph/'+m2.group(1)).read()[:900])
