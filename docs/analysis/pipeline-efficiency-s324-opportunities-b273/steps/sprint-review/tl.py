import json,re,collections
sp=[json.loads(l) for l in open('/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/spawns.jsonl')]
rs=[s for s in sp if s['sprint']==324 and '2026-11-29T00:15'<=s['start']<'2026-11-29T13:40']
seat=[s for s in rs if re.search(r'part \d+|cross',s['description'],re.I) and s['role'] in('architect','tea','pm','qa','dev')]
print('seats first start',min(s['start'] for s in seat),'last end',max(s['end'] for s in seat))
c=collections.Counter(s['start'][11:15] for s in seat); print(sorted(c.items()))
seatids=set(id(s) for s in seat)
for s in sorted(rs,key=lambda s:s['start']):
    if id(s) in seatids: continue
    print(s['start'][11:19],s['end'][11:19],round(s['minutes'],1),s['role'],s['model_ran'],s['description'][:48],round(s['usd'],1))
