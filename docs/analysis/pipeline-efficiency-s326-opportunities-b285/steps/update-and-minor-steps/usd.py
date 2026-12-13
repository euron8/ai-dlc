import sys,csv,importlib.util,os
sys.path.insert(0,'/Users/n8/git/ai-dlc-285-efficiency/docs/analysis/pipeline-efficiency-s317-s320/scripts')
os.environ.setdefault('EXTRACT_WIN_END','2026-12-12T20:00:00Z')
import roll
OUT='/private/tmp/claude-501/s/585330788598/scratchpad/out'
rows=list(csv.DictReader(open(OUT+'/steps.csv')))
roll.derive_constants(OUT,rows)
HM=roll.hosted_mix(rows,'lead')
for r in rows:
    if r['bucket']!='ai-dlc-update' or r['step']!='pre-step': continue
    n=int(r['sprint'])
    if n<324: continue
    mix=dict(HM.get(n,{}))
    if sum(mix.values())<=0: mix=dict(HM.get(roll.FALLBACK.get(n),{}))
    P,P5=roll.P,roll.P5
    out={}
    for seat in('lead','sub'):
        out[seat]=(roll.usd(r,seat),roll.usd(r,seat,prices=P5,tier=False),roll.usd(r,seat,prices=P,tier=False))
    te=roll.usd(r,'lead',True,mix)
    print('s%d'%n,'API tiered/5m/1h lead',[round(x,1) for x in out['lead']],'sub',[round(x,1) for x in out['sub']],'lead token-eq tiered',None if te is None else round(te,1),'mix',mix, 'fallback',roll.FALLBACK.get(n))
