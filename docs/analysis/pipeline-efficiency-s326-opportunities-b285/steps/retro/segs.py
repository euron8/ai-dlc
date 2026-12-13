import json,sys
for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/segs.jsonl'):
    d=json.loads(l)
    if d.get('sprint') in (325,326) and 'retro' in str(d.get('step')):
        print({k:(v if not isinstance(v,(dict,list)) else '...') for k,v in d.items()})
