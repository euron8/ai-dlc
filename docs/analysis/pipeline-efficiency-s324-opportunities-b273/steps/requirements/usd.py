import sys,csv
sys.path.insert(0,'/Users/n8/git/ai-dlc-wt-273-efficiency/docs/analysis/pipeline-efficiency-s317-s320/scripts')
import roll
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
rows=list(csv.DictReader(open(O+'steps.csv')))
for st in ('requirements','gate-validation[requirements]','research-requirements'):
  for r in rows:
    if r['step']==st and r['sprint'] in ('318','319','320','321','322','323','324') and r['bucket']=='pipeline':
        sub1=roll.usd(r,'sub',tier=False); sub5=roll.usd(r,'sub',prices=roll.P5,tier=False); subt=roll.usd(r,'sub')
        print(st[:22],r['sprint'],'sub$ 1h=%.1f 5m=%.1f tiered=%.1f'%(sub1,sub5,subt),'sub_active_h',r['sub_active_h'],'elapsed',r['elapsed_h'],'active',r['active_h'],'opw',r['op_wait_h'],'agw',r['agent_wait_h'],'humans',r['humans'],'comp',r['compactions'])
