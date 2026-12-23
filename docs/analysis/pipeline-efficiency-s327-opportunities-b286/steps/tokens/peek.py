import json,collections
D='/private/tmp/claude-501/s/993211726063/scratchpad/tokens-subagent.W32KnP/'
R=[json.loads(l) for l in open(D+'spawns_x.jsonl')]
x=[r for r in R if r['sprint']==327]
print('missing',sum(r.get('missing',0) for r in R),'zero-call',sum(1 for r in x if not r.get('calls')))
r=[r for r in x if r['role']=='adversary' and r['step']=='stories-test-strategy' and 'story' in r['description'].lower()][0]
print(r['description'],r['model_ran'],r['comp']['sys'],r['comp']['systxt'])
print(sum(r['comp']['tools'].values()),r['comp']['tools'])
for t in r['comp']['tail']: print(t)
print(r['brief'][:3500])
for t in r['tools']: print(t[0],t[1][:110],t[2],t[3],t[4],t[5])
print(r['calls'][:3], r['advs'])
print(collections.Counter(c[7] for r in x for c in r['calls']))
print(collections.Counter(a[1] for r in x for a in r['advs']))
print(sum(c[6] for r in x for c in r['calls']), sum(c[2] for r in x for c in r['calls']))
