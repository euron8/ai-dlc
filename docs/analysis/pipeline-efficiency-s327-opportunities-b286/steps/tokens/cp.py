import json,collections
exec(open('an.py').read().replace("__name__=='__main__'","False"))
T=[json.loads(l) for l in open('/private/tmp/claude-501/s/993211726063/scratchpad/out/tools.jsonl')]
lat=collections.Counter()
for t in T:
    if t['tool']=='advisor' and t['lat']: lat[t['unit']]+=t['lat']
g=collections.defaultdict(list)
for r in S(327):
    if r['seat'] in('dispatcher',):continue
    g[rnd(r)].append(r)
tot=0;n=0;span=0
import datetime
def ts(x): return datetime.datetime.fromisoformat(x.replace('Z','+00:00')).timestamp()
for k,v in g.items():
    if len(v)<5: continue
    last=max(v,key=lambda r:r['end']); tot+=lat[last['unit']]; n+=1; span+=ts(last['end'])-ts(min(r['start'] for r in v))
print('waves',n,'last-member advisor h',round(tot/3600,2),'first-start..last-end h',round(span/3600,1))
