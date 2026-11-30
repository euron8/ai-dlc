import csv
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
for r in csv.DictReader(open(O+'steps.csv')):
    if r['sprint'] in ('321','322','323','324') and 'stories' in r['step']:
        print({k:r[k] for k in ('sprint','bucket','step','active_h','agent_wait_h','op_wait_h','elapsed_h','compactions','segments','sub_active_h','humans','lead_tool_kb','sub_hook_kb')})
        print('   lead calls', {k:r[k] for k in r if k.startswith('lead_') and k.endswith('_calls') and r[k] not in ('0','0.0')})
