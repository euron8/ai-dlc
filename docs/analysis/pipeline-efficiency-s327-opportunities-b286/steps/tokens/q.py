"""q.py: 2nd-advisor $, advisor seconds (out/tools.jsonl), party yield by model, top spawn types, 1h, cross-shard. python3 -I q.py"""
import collections, re, json, os, glob
exec(open('/private/tmp/claude-501/s/993211726063/scratchpad/tokens-subagent.W32KnP/an.py').read().replace("__name__=='__main__'","False"))
x=S(327)
g=collections.defaultdict(lambda:[0,0.0,0,0.0])
for r in x:
    for i,a in enumerate(r['advs']):
        v=g[r['seat']]; k=0 if i==0 else 2; v[k]+=1; v[k+1]+=advc(a)
print('advisor first n,$ / later n,$:',{k:[v[0],round(v[1],1),v[2],round(v[3],1)] for k,v in sorted(g.items(),key=lambda kv:-kv[1][1])})
print('total later', sum(v[2] for v in g.values()), round(sum(v[3] for v in g.values()),1))
ids={r['unit'] for r in x}
T=[json.loads(l) for l in open('/private/tmp/claude-501/s/993211726063/scratchpad/out/tools.jsonl')]
print(list(T[0].keys()))
a=[t for t in T if t['tool']=='advisor' and t.get('unit') in ids]
key=[k for k in ('dur','latency','secs','s','seconds','lat') if a and k in a[0]]
print(len(a), a[0] if a else None)
# party yield
d={}
for r in x:
    if r['seat']!='party seat': continue
    w=[t[1] for t in r['tools'] if t[0] in('Write','Edit') and t[5] is False and '/party-mode/' in t[1]]
    if not w: continue
    d.setdefault(os.path.join('/Users/n8/git/graph',w[0]) if not w[0].startswith('/') else w[0],[]).append(r)
y=collections.defaultdict(lambda:[0,0,0.0,0,0,0])
for f,rs in d.items():
    if not os.path.exists(f): continue
    t=open(f,errors='replace').read(); H=re.findall(r'(?m)^##+ +([^\n]*)',t)
    F=[h for h in H if re.match(r'(F|ADV|[A-Z]{1,6})-?\w*\d',h)]
    r=rs[0]; k=(r['role'],r['model_ran'],r['step']); v=y[r['role'],r['model_ran']]
    v[0]+=len(rs); v[1]+=len(F); v[2]+=sum(q['d5']+q['adv'] for q in rs); v[3]+=sum(bool(re.search(r'critical',h,re.I)) for h in F); v[4]+=sum(bool(re.search(r'major',h,re.I)) for h in F); v[5]+=sum(not F for _ in [0])
print('party (role,model): spawns, finding headings, $, critical, major, zero-finding files')
for k,v in sorted(y.items()): print(k,v[0],v[1],round(v[2],1),v[3],v[4],v[5])
# deliverables never read by any later subagent
wr={}
for r in x:
    for t in r['tools']:
        if t[0]=='Write' and t[5] is False and '_bmad-output' in t[1]: wr[os.path.basename(os.path.dirname(t[1]))+'/'+os.path.basename(t[1])]=(r['seat'],r['unit'],t[7])
blob=collections.defaultdict(set)
reads=[(r['unit'],t[1]) for r in x for t in r['tools'] if t[0]!='Write' and t[5] is False]
n=collections.Counter(); un=collections.Counter(); kb=collections.Counter()
for k,(seat,u,sz) in wr.items():
    n[seat]+=1
    if not any(k in a and uu!=u for uu,a in reads): un[seat]+=1; kb[seat]+=sz
print('written, not named by another subagent tool call:',{k:(un[k],n[k],round(kb[k]/1e3)) for k in n})
# top spawn types = seat x step
g=collections.defaultdict(list)
for r in x: g[(r['seat'],r['step'].split('[')[0])].append(r)
tot=sum(r['d5']+r['adv'] for r in x); top=sorted(g.items(),key=lambda kv:-sum(r['d5']+r['adv'] for r in kv[1]))[:10]
print('total exec+adv',round(tot,1),'top10',round(sum(sum(r['d5']+r['adv'] for r in v) for k,v in top),1))
for k,v in top: print(k,len(v),'exec5m',round(sum(r['d5'] for r in v),1),'1h',round(sum(r['d1'] for r in v),1),'adv',round(sum(r['adv'] for r in v),1),'med',round(med([r['d5']+r['adv'] for r in v]),2),'p90',round(p90([r['d5']+r['adv'] for r in v]),2))
# opus seats repriced at sonnet (exec only)
def son(c):
    i,o,cr,_=P['sonnet']; return (c[1]*i+c[4]*o+c[3]*cr+c[2]*1.25*i)/1e6
g=collections.defaultdict(lambda:[0,0])
for r in x:
    if r['model_ran']=='opus': v=g[r['seat']]; v[0]+=r['d5']-sum(map(son,r['calls'])); v[1]+=r['d1']-sum((c[1]*2+c[4]*10+c[3]*.1+c[2]*4)/1e6 for c in r['calls'])
print('opus->sonnet exec saving 5m,1h', {k:[round(a,1),round(b,1)] for k,(a,b) in sorted(g.items(),key=lambda kv:-kv[1][0])}, round(sum(v[0] for v in g.values()),1), round(sum(v[1] for v in g.values()),1))
# adversarial shards per pass
g=collections.defaultdict(list)
for r in x:
    if r['seat'] in ('adversarial shard','adversarial cross shard'): g[rnd(r)].append(r)
for k,v in sorted(g.items()): print(k,len(v),round(sum(r['d5'] for r in v),1),'+adv',round(sum(r['adv'] for r in v),1))
