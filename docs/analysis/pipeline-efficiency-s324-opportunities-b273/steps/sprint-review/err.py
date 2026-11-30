import json,re,collections
sp=[json.loads(l) for l in open('../out.efQCR6/spawns.jsonl')]
rs=[s for s in sp if s['sprint']==324 and '2026-11-29T00:15'<=s['start']<'2026-11-29T13:40']
pat=re.compile(r'API Error|rate.limit|overloaded|529|capacity|errored|529|Request timed out|usage limit',re.I)
n=0
for s in rs:
    t=s.get('final_text') or ''
    if pat.search(t): n+=1; print(s['role'],s['description'][:50],t[:120].replace('\n',' '))
print('matches',n,'of',len(rs))
ctl=sum(1 for s in rs if 'seat-complete' in (s.get('final_text') or ''))
print('control: final_text with seat-complete',ctl)
# seat durations
import statistics
for role in ('architect','tea','pm','qa','dev'):
    m=[s['minutes'] for s in rs if s['role']==role and s['sess'].startswith('c0afda')]
    print(role,len(m),round(statistics.mean(m),1),round(max(m),1),round(sum(m)))
