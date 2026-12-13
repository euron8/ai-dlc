import json,csv,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
for r in csv.DictReader(open(O+'steps.csv')):
    if r['sprint'] in('325','326'):
        print(r['sprint'],r['bucket'],r['step'],'act',r['active_h'],'aw',r['agent_wait_h'],'el',r['elapsed_h'],'op',r['op_wait_h'],'comp',r['compactions'],'subact',r['sub_active_h'])
for l in open(O+'segs.jsonl'):
    s=json.loads(l)
    if s['sprint'] in(325,326) and s['kind']=='lead' and s['step'] in('implementation','gate-validation[implementation]','bug-investigation'):
        print(s['sprint'],s['sess'][:8],s['step'],s['first'],s['last'],round(s['active']/3600,2),s['lines'],s['compactions'])
