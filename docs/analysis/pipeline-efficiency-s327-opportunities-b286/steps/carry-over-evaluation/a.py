import json,collections,datetime as dt
O='/private/tmp/claude-501/s/993211726063/scratchpad/out/'
L=lambda f:[json.loads(l) for l in open(O+f)]
S=L('segs.jsonl');P=L('spawns.jsonl');U=L('units.jsonl')
def T(x): return dt.datetime.fromisoformat(x.replace('Z','+00:00'))
steps=('carry-over-evaluation','gate-validation[carry-over-evaluation]','route','route-fresh-start','pre-step','gate-validation[pre-step]')
for sp in (324,325,327):
    print('== s%d lead segs carry-over'%sp)
    for s in sorted(S,key=lambda s:s['first']):
        if s['sprint']==sp and s['kind']=='lead' and 'carry-over' in s['step']:
            print(s['step'],s['sess'][:8],s['first'][5:19],s['last'][5:19],'active',round(s['active']/60,1),'opw',round(s['op_wait']/60,1),'agw',round(s['agent_wait']/60,1),'gap',round(s.get('gap',0)/60,1),'comp',s['compactions'],'hum',s['humans'],'tok',{k:v[:4] for k,v in s['tok'].items()})
    sub=[p for p in P if p['sprint'] in (sp,'s%d'%sp,str(sp)) and 'carry-over' in p['step']]
    print('spawns',len(sub),'usd',round(sum(p['usd'] for p in sub),1),'min',round(sum(p['minutes'] for p in sub)))
    c=collections.defaultdict(lambda:[0,0,0,0])
    for p in sub:
        x=c[(p['step'],p['role'],p['model_ran'])];x[0]+=1;x[1]+=p['usd'];x[2]+=p['minutes'];x[3]+=p['calls']
    for k,v in sorted(c.items()): print('  ',k,v[0],round(v[1],1),round(v[2]),v[3])
