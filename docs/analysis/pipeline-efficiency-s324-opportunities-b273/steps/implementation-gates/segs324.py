import json,sys
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
sp=int(sys.argv[1])
rows=[json.loads(l) for l in open(O+'segs.jsonl')]
rows=[r for r in rows if r['sprint']==sp and r['kind']=='lead' and r['step'] in ('implementation','gate-validation[implementation]')]
rows.sort(key=lambda r:r['first'])
for r in rows:
    calls=sum(v[4] for v in r['tok'].values())
    print(r['unit'][:8],r['step'][:5] if r['step']=='implementation' else 'g-v', r['first'][5:16],r['last'][5:16],'act_min',round(r['active']/60),'opw_min',round(r['op_wait']/60),'agw_min',round(r['agent_wait']/60),'compact',r['compactions'],'calls',calls)
