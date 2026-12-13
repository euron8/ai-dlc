import json
sp=[json.loads(l) for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/spawns.jsonl')]
rows=[s for s in sp if s['sprint']==325 and 'carry-over-evaluation' in s['step']]
rows.sort(key=lambda s:s['start'])
for s in rows: print(s['start'][5:19],s['end'][11:19],s['role'],s['model_ran'],'%.1f'%s['minutes'],s['calls'],'%.2f'%s['usd'],s['step'][:4],s['description'][:60])
print(len(rows))
