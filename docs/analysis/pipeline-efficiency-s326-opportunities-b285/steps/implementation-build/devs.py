import json
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
for l in open(O+'spawns.jsonl'):
    r=json.loads(l)
    if r['sprint'] in(325,326) and ('implementation' in r['step'] or r['step']=='bug-investigation') and r['role'] in('dev','dev-escalated','pre-reviewer','code-reviewer','code-reviewer-escalated','qa','ops'):
        print(r['sprint'],r['sess'][:8],r['start'][5:19],r['end'][11:19],r['role'][:12],r['step'][:22],'%5.1fm $%.2f'%(r['minutes'],r['usd']),r['description'][:70])
