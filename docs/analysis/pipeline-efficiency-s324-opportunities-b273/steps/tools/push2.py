import json,re,statistics
R=[json.loads(l) for l in open('calls.jsonl')]
P=[r for r in R if r['kind']=='lead' and r['tool']=='Bash' and re.search(r'\bgit (?:-C \S+ )?push\b',r['cmd'])]
def show(name,L):
    f=[r['lat'] for r in L if r['lat']>=5]
    print(f"{name:34} calls {len(L):3d} (fg>=5s {len(f):3d}) total {sum(r['lat'] for r in L):6.0f}s  fg mean {sum(f)/max(1,len(f)):5.0f}s median {statistics.median(f) if f else 0:5.0f}s p90 {sorted(f)[int(.9*len(f))] if f else 0:5.0f}s max {max(f) if f else 0:.0f}")
show('s323',[r for r in P if r['sprint']==323])
s=[r for r in P if r['sprint']==324]
show('s324 all',s)
show('s324 before 0.1265.0 (11-27 01:43Z)',[r for r in s if r['ts']<'2026-11-27T01:43:22Z'])
show('s324 from 0.1265.0',[r for r in s if r['ts']>='2026-11-27T01:43:22Z'])
# errors and hook-red
print('is_error s324',sum(r['err'] for r in s),'s323',sum(r['err'] for r in P if r['sprint']==323))
# multi-command push: with 'sleep' or 'tail' etc: show 3 sample fg cmds
for r in [r for r in s if r['lat']>=60][:4]: print(round(r['lat']),r['cmd'][:140].replace('\n',' '))
