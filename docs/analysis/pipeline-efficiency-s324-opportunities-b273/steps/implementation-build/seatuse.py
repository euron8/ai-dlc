import json,glob,os,collections
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
meta={}
for l in open(O+'spawns.jsonl'):
    r=json.loads(l)
    if r['sprint'] in (323,324): meta[r['unit']]=r
c=collections.defaultdict(collections.Counter)
for f in glob.glob(H+'*/subagents/agent-*.jsonl'):
    u=f.split('/')[-1][:-6]
    if u not in meta: continue
    sp=meta[u]['sprint']
    c[sp]['files']+=1
    for l in open(f):
        if 'suite-admission' not in l and 'pytest-footprint-watchdog' not in l and 'NEVERPRESENT_x9q' not in l: continue
        try: x=json.loads(l)
        except: continue
        if x.get('type')!='assistant': continue
        for b in x['message'].get('content',[]) if isinstance(x['message'].get('content'),list) else []:
            if b.get('type')=='tool_use' and b['name']=='Bash':
                cmd=b['input'].get('command','')
                if 'suite-admission.sh' in cmd: c[sp]['suite-admission.sh bash calls']+=1
                if 'pytest-footprint-watchdog' in cmd: c[sp]['pytest-footprint-watchdog calls']+=1
                if 'NEVERPRESENT_x9q' in cmd: c[sp]['never']+=1
print({k:dict(v) for k,v in c.items()})
