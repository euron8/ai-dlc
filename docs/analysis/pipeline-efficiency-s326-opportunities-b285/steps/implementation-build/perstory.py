import json,re,collections,sys
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
rs=[json.loads(l) for l in open(O+'spawns.jsonl')]
GROUP={'dev':'dev','dev-escalated':'dev','pre-reviewer':'pre','code-reviewer':'g1','code-reviewer-escalated':'g1','qa':'g2','ops':'ops','remediator':'rem','gate-adjudicator':'adj','adversary':'adv','analyst':'ana','pm-escalated':'pm'}
for SP in (324,325,326):
    st=collections.defaultdict(lambda: collections.defaultdict(lambda:[0,0.0,0.0]))
    first={}
    unm=collections.defaultdict(lambda:[0,0.0,0.0])
    for r in rs:
        if r['sprint']!=SP: continue
        if not ('implementation' in r['step'] or 'bug-investigation' in r['step']): continue
        d=re.sub(r'(?i)s?%d[- ]'%SP,'',r['description'])
        m=re.search(r'(?<![\d.])(\d)[.-](\d{1,2})(?![\d.])',d)
        g=GROUP.get(r['role'],r['role'])
        if not m:
            x=unm[g]; x[0]+=1;x[1]+=r['minutes'];x[2]+=r['usd']; continue
        k=m.group(1)+'.'+m.group(2)
        x=st[k][g]; x[0]+=1;x[1]+=r['minutes'];x[2]+=r['usd']
        if g=='dev' and (k not in first or r['start']<first[k]): first[k]=r['start']
    print('== s%d'%SP)
    tot=0
    for k in sorted(st,key=lambda k:tuple(int(a) for a in k.split('.'))):
        v=st[k]; t=sum(a[2] for a in v.values()); tot+=t
        print(k.ljust(5),'firstdev',first.get(k,'-')[5:16],'total $%6.1f'%t,' '.join('%s:%d/$%.1f'%(g,a[0],a[2]) for g,a in sorted(v.items())))
    print(' storysum $%.1f stories=%d mean $%.1f'%(tot,len(st),tot/max(1,len(st))))
    print(' unassigned',{g:(a[0],round(a[2],1)) for g,a in unm.items()}, 'sum $%.1f'%sum(a[2] for a in unm.values()))
