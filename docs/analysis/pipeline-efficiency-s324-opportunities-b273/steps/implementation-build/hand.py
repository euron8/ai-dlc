import json,glob,re,collections,os
D='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-impl-build.xdj9Ov/'
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
# lead gate-transition calls
tot=collections.Counter(); ref=collections.Counter(); arms=collections.Counter()
for f in glob.glob(D+'lead_*.jsonl'):
    for l in open(f):
        r=json.loads(l)
        if r.get('ev') or r.get('name')!='Bash': continue
        inp=r.get('inp') or ''
        m=re.search(r'gate-transition\.sh\s+(\S+)\s+(\S+)',inp)
        if not m: continue
        g=m.group(2)
        tot[g]+=1
        h=r.get('rhead') or ''
        if 'REFUSED' in h:
            ref[g]+=1
            for a in re.findall(r'REFUSED[^:\n]*:?\s*([a-z0-9-]+)',h)[:2]: arms[(g,a)]+=1
print('gate-transition calls by gate arg',dict(tot)); print('with REFUSED in first 400 chars',dict(ref)); print(arms.most_common(12))
# dev transcripts: count handoff validator runs and --dev-check
dev=[]
for l in open(O+'spawns.jsonl'):
    r=json.loads(l)
    if r['sprint'] in (323,324) and r['role'] in('dev','dev-escalated') and r['step'] in('implementation','gate-validation[implementation]'): dev.append(r)
c=collections.defaultdict(collections.Counter)
for r in dev:
    fs=glob.glob(H+'*/subagents/'+r['unit']+'.jsonl')
    if not fs: continue
    for l in open(fs[0]):
        if 'validate-handoff-evidence' not in l and 'NEVERPRESENT_x9q' not in l: continue
        x=json.loads(l)
        if x.get('type')!='assistant': continue
        for b in x['message'].get('content',[]) if isinstance(x['message'].get('content'),list) else []:
            if b.get('type')=='tool_use' and b['name']=='Bash':
                cmd=(b['input'] or {}).get('command','')
                if 'validate-handoff-evidence' in cmd:
                    c[r['sprint']]['handoff-validator calls']+=1
                    if '--dev-check' in cmd: c[r['sprint']]['--dev-check']+=1
                if 'NEVERPRESENT_x9q' in cmd: c[r['sprint']]['never']+=1
    c[r['sprint']]['seats']+=1
print({k:dict(v) for k,v in c.items()})
