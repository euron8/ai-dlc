import json, re
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
rx59=re.compile(r'(Create story 5\.9|story 5\.9|5-9 party|5-9 elicit|5\.9 |Adversary 5\.9|Story 5\.9)',re.I)
rxts=re.compile(r'(Adversary ts p3|Test-strategy serial verify|test-strategy section|Lane 1 serial remediator: F-4|Record-only re-run of lane-1|test-strategy p4|test-strategy adversarial p5|p5 cross shard seat|Fix strategy mapping)',re.I)
g59=[];gts=[]
for l in open(O+'spawns.jsonl'):
    d=json.loads(l)
    if d.get('sprint')!=324 or 'role' not in d: continue
    s=d['start']; ds=d.get('description') or ''
    if d['step']=='stories-test-strategy' or d['step']=='gate-validation[stories-test-strategy]': continue
    if s<'2026-11-24T21:00' or s>'2026-11-27T21:00': continue
    if d['role'] in ('dev','qa','code-reviewer','gate-adjudicator','ops','pre-reviewer') and 'story 5.9' not in ds.lower(): continue
    if rx59.search(ds) and 'Dev story' not in ds and 'Gate-' not in ds and 'gate-' not in ds.lower().replace('gate-3','') and 'QA' not in ds and 'AC14' not in ds and 'closing' not in ds.lower(): g59.append(d)
    elif rxts.search(ds): gts.append(d)
# p4/p5 strategy shards by time window
for l in open(O+'spawns.jsonl'):
    d=json.loads(l)
    if d.get('sprint')==324 and 'role' in d and d['role']=='adversary' and (('2026-11-25T14:45'<=d['start']<='2026-11-25T14:50') or ('2026-11-25T15:52'<=d['start']<='2026-11-25T16:02')) and d not in gts: gts.append(d)
def rep(n,g):
    g.sort(key=lambda d:d['start'])
    print(n,len(g),'usd %.2f'%sum(d['usd'] for d in g),'agentmin %.1f'%sum(d['minutes'] for d in g),g[0]['start'],g[-1]['end'])
    from collections import Counter
    print('   roles',dict(Counter(d['role'] for d in g)))
rep('story5.9 planning family outside step label',g59)
rep('strategy p3-p5 + fixes outside step label',gts)
for d in g59+gts: pass
