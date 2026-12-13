import sys,csv
sys.path.insert(0,'/Users/n8/git/ai-dlc-285-efficiency/docs/analysis/pipeline-efficiency-s317-s320/scripts')
import roll
rows=list(csv.DictReader(open('/private/tmp/claude-501/s/585330788598/scratchpad/out/steps.csv')))
for st in ('requirements','gate-validation[requirements]','research-requirements','discovery'):
  for r in rows:
    if r['step']==st and r['sprint'] in ('321','322','323','324','325','326') and r['bucket']=='pipeline':
        print(st[:22],r['sprint'],'sub$ 1h=%.1f 5m=%.1f tiered=%.1f'%(roll.usd(r,'sub',tier=False),roll.usd(r,'sub',prices=roll.P5,tier=False),roll.usd(r,'sub')),'sub_act',r['sub_active_h'],'el',r['elapsed_h'],'act',r['active_h'],'opw',r['op_wait_h'],'agw',r['agent_wait_h'],'hum',r['humans'],'comp',r['compactions'],'seg',r['segments'])
print('s326 rows with req/disc:',sum(1 for r in rows if r['sprint']=='326' and ('requirements' in r['step'] or 'discovery' in r['step'])),' control s325:',sum(1 for r in rows if r['sprint']=='325' and 'requirements' in r['step']))
