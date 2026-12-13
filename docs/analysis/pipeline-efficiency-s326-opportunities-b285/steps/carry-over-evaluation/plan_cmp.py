import json,collections
exec(open('rounds.py').read().split("print('== spawns")[0])
def cost(s):
    a=b=0
    for k,d in U[s['unit']].items():
        f=fam(k.split('|',1)[1]); a+=usd(d,P,f); b+=usd(d,P5,f)
    return a,b
agg=collections.defaultdict(lambda:[0,0.0,0.0,0.0])
for s in sp:
    if s['sprint']!=325: continue
    st=s['step']
    if 'implementation' in st or st.startswith(('deploy','retro','sprint-review','gate-validation[retro','handoff','gate-validation[handoff')) : continue
    a,b=cost(s); o=agg[st]; o[0]+=1;o[1]+=s['minutes'];o[2]+=a;o[3]+=b
T=[0,0,0,0]
for k,v in sorted(agg.items()):
    print('s325 %-40s n=%3d min=%6.0f 1h=%7.1f 5m=%7.1f'%((k,)+tuple(v)))
    for i in range(4):T[i]+=v[i]
print('s325 planning total',T)
T=[0,0,0,0]
for s in sp:
    if s['sprint']==326 and s['start']<'2026-12-11T03:10' :
        a,b=cost(s);T[0]+=1;T[1]+=s['minutes'];T[2]+=a;T[3]+=b
print('s326 pre-impl (start<12-11T03:10) n/min/1h/5m',T)
