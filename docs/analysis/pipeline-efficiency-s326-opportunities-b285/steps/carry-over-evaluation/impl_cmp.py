import json,collections
exec(open('rounds.py').read().split("print('== spawns")[0])
def cost(s):
    a=b=0
    for k,d in U[s['unit']].items():
        f=fam(k.split('|',1)[1]); a+=usd(d,P,f); b+=usd(d,P5,f)
    return a,b
for sprint in (325,326):
    agg=collections.defaultdict(lambda:[0,0.0,0.0])
    for s in sp:
        if s['sprint']!=sprint: continue
        g='planning' if any(x in s['step'] for x in ('carry-over','requirements','architecture','stories-test','route-fresh','bug-investigation','pre-step')) else ('impl+gates' if 'implementation' in s['step'] else 'review/deploy/retro')
        a,b=cost(s); o=agg[g]; o[0]+=1;o[1]+=a;o[2]+=b
    print(sprint,{k:(v[0],round(v[1],1),round(v[2],1)) for k,v in agg.items()})
