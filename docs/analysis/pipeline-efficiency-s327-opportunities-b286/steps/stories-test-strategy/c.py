import json, datetime as dt, collections, re
S='/private/tmp/claude-501/s/993211726063/scratchpad/out/'
def t(s): return dt.datetime.fromisoformat(s.replace('Z','+00:00'))
sp=[json.loads(l) for l in open(S+'spawns.jsonl')]
x=sorted([a for a in sp if a['sprint']==327 and a['start']>='2026-12-15T21:14' and a['start']<'2026-12-16T01:30'],key=lambda a:a['start'])
for a in x:
    d=a['description']
    print(a['start'][11:19],a['end'][11:19],a['role'][:18],a['step'][:12],round(a['usd'],2),a['tok'] if False else '',d[:60])
