import json
for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/segs.jsonl'):
    r=json.loads(l)
    if r['sprint'] in (325,326) and ('carry' in r['step'] or r['step'] in ('route-fresh-start','route','pre-step') and r.get('kind')=='lead'):
        print(r['unit'][:8],r['sprint'],r['step'],r['first'][5:19],r['last'][5:19],'act%.0f op%.0f aw%.0f'%(r['active']/60,r['op_wait']/60,r['agent_wait']/60),'hum',r['humans'],'comp',r['compactions'])
