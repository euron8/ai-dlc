import json,os
D=os.path.dirname(os.path.abspath(__file__))
for spr in (322,323):
    R=json.load(open(D+'/sess%d.json'%spr))
    upd=[r for r in R if r['skills'].get('ai-dlc-update') and (r['vers'] or r['pull'] or r['push'])]
    pulls=set()
    for r in upd:
        for v in r['vers']: pulls.add(v)
    print(spr,'update sessions',len(upd),'distinct reconcile/self-update branches',len(pulls))
    for r in sorted(upd,key=lambda r:r['first']):
        print(' ',r['unit'][:8],r['first'][5:16],'act %.0f'%r['active'],'calls',r['calls'],'cmp',r['comp'],'asks',r['asks'],'aw %.0f'%(r['askwait']/60),'sp',r['spawns'],'push',r['push'],list(r['vers']),{k:v for k,v in r['steps'].items() if k!='pre-step'})
    print(' TOTAL act %.0f calls %d cmp %d asks %d spawns %d'%(sum(r['active'] for r in upd),sum(r['calls'] for r in upd),sum(r['comp'] for r in upd),sum(r['asks'] for r in upd),sum(r['spawns'] for r in upd)))
