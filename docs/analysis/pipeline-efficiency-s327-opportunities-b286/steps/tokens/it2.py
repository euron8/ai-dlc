import json,collections,re,os
exec(open('sj.py').read().split('for a in (sys.argv[1:]')[0])
def bp(r):
    for t in r['tools']:
        if t[0]=='Read' and t[5] is False and t[1].endswith('.brief'): return t[1]
T3=('Read','Bash','mcp__plugin_context-mode_context-mode__ctx_execute')
# requirements shards
g=collections.Counter(); ex=collections.Counter()
for r in S(327):
    if r['seat']!='adversarial shard' or r['step']!='requirements': continue
    p=bp(r); b=open(p).read() if p and os.path.exists(p) else r['brief']
    sp=[(int(a),int(z)) for a,z in re.findall(r'(?:Scope|Subject|span)[^\n]{0,120}?lines (\d+)\s*[-–]\s*(\d+)',b,re.I)]
    g['n']+=1
    if not sp: g['nospan']+=1; continue
    for t in r['tools']:
        if t[0] not in T3 or t[5] is not False or cls(t[1]) not in ('PRD','SPEC','architecture','stories'): continue
        w,c=carried(r,t)
        if t[0]=='Read':
            lo=t[2] or 1; hi=lo+(t[3] or 2000)-1
            fr=min(1,sum(max(0,min(hi,z)-max(lo,a)+1) for a,z in sp)/(hi-lo+1)) if cls(t[1])=='PRD' else 0
        else: ex['bash/ctx $']+=w+c; ex['bash/ctx KB']+=t[4]/1e3; continue
        ex['in $']+=(w+c)*fr; ex['out $ '+cls(t[1])]+=(w+c)*(1-fr); ex['in KB']+=t[4]*fr/1e3; ex['out KB']+=t[4]*(1-fr)/1e3
print('req shards',dict(g),{k:round(v,1) for k,v in ex.items()})
# advisor wall
T=[json.loads(l) for l in open('/private/tmp/claude-501/s/993211726063/scratchpad/out/tools.jsonl')]
lat=collections.Counter()
for t in T:
    if t['tool']=='advisor' and t['lat']: lat[t['unit']]+=t['lat']
serial=('fan-in','remediator lane (serial)','author chain','analyst','adjudicator')
h=collections.Counter()
for r in S(327): h[r['seat']]+=lat[r['unit']]
print('serial-seat advisor h', {k:round(h[k]/3600,2) for k in serial}, round(sum(h[k] for k in serial)/3600,2))
W=collections.defaultdict(list)
for r in S(327):
    if r['seat'] not in serial+('dispatcher',): W[rnd(r)].append(r)
import datetime
def ts(x): return datetime.datetime.fromisoformat(x.replace('Z','+00:00')).timestamp()
cap=raw=0;n=0
for v in W.values():
    if len(v)<2: continue
    v.sort(key=lambda r:r['end']); l=v[-1]; raw+=lat[l['unit']]; cap+=min(lat[l['unit']],ts(l['end'])-ts(v[-2]['end'])); n+=1
print('parallel waves',n,'last member advisor h',round(raw/3600,2),'capped at gap to next',round(cap/3600,2))
