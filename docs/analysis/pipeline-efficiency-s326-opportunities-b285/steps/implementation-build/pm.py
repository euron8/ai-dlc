import json
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
for l in open(O+'spawns.jsonl'):
    r=json.loads(l)
    if r['sprint']==326 and r['role'] in('pm-escalated','adversary','analyst') and ('implementation' in r['step'] or 'bug' in r['step']):
        print(r['role'],r['step'][:30],r['start'][5:16],'%.1fm $%.2f'%(r['minutes'],r['usd']),r['description'][:75])
