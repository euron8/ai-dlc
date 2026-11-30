import json,glob,os,collections
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
res=collections.defaultdict(collections.Counter)
for l in open(O+'spawns.jsonl'):
    r=json.loads(l)
    if not(r['sprint'] in (323,324) and r['role'] in('dev','dev-escalated') and r['step'] in('implementation','gate-validation[implementation]')): continue
    fs=glob.glob(H+'*/subagents/'+r['unit']+'.jsonl')
    if not fs: continue
    cmds=[]
    for l2 in open(fs[0]):
        try: x=json.loads(l2)
        except: continue
        if x.get('type')!='assistant': continue
        for b in x['message'].get('content',[]) if isinstance(x['message'].get('content'),list) else []:
            if b.get('type')=='tool_use': cmds.append((b['name'],(b['input'] or {}).get('command','') if isinstance(b['input'],dict) else ''))
    sp=r['sprint']; res[sp]['seats']+=1
    bash=[c for n,c in cmds if n=='Bash']
    if any('validate-handoff-evidence' in c for c in bash): res[sp]['seats ran validator']+=1
    # validator among last 3 Bash calls
    if any('validate-handoff-evidence' in c for c in bash[-3:]): res[sp]['validator in last 3 Bash']+=1
    if bash and 'validate-handoff-evidence' in bash[-1]: res[sp]['validator is last Bash']+=1
print({k:dict(v) for k,v in res.items()})
